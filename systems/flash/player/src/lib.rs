//! Hopper's Flash player. The host (systems/flash in Go) puts a movie in,
//! runs time forward and takes pictures and sound out. All there is of a
//! running movie lies in this module's memory, so a copy of the memory is a
//! save state.

mod cover;
mod filters;
mod look;
mod raster;
mod soft;

use ruffle_core::backend::audio::{
    AudioBackend, AudioMixer, DecodeError, RegisterError, SoundHandle, SoundInstanceHandle, SoundStreamInfo, SoundTransform, swf,
};
use ruffle_core::backend::log::LogBackend;
use ruffle_core::backend::navigator::{ErrorResponse, NavigationMethod, NavigatorBackend, OwnedFuture, Request, SuccessResponse};
use ruffle_core::backend::storage::StorageBackend;
use ruffle_core::backend::ui::{
    DialogResultFuture, FileFilter, FontDefinition, FullscreenError, LanguageIdentifier, MouseCursor, MultiDialogResultFuture, US_ENGLISH,
    UiBackend,
};
use ruffle_core::config::Letterbox;
use ruffle_core::events::{KeyDescriptor, KeyLocation, LogicalKey, MouseButton, MouseWheelDelta, NamedKey, PhysicalKey, TextControlCode};
use ruffle_core::font::FontQuery;
use ruffle_core::impl_audio_mixer_backend;
use ruffle_core::indexmap::IndexMap;
use ruffle_core::loader::Error;
use ruffle_core::socket::{ConnectionState, SocketAction, SocketHandle};
use ruffle_core::tag_utils::SwfMovieData;
use ruffle_core::{FloatDuration, Player, PlayerBuilder, PlayerEvent, StageScaleMode, TickMode};
use std::any::Any;
use std::borrow::Cow;
use std::cell::{Cell, RefCell};
use std::collections::BTreeMap;
use std::rc::Rc;
use std::sync::{Arc, Mutex};
use std::time::Duration;
use url::Url;

#[link(wasm_import_module = "hopper")]
unsafe extern "C" {
    /// A line for the log: kind 0 the movie's own, 1 the player's, 2 a crash.
    fn log(kind: u32, at: *const u8, len: usize);
    /// Looks for a file beside the movie: its length, or -1.
    fn file_size(url: *const u8, len: usize) -> i64;
    /// The file last asked for with file_size, put at `to`.
    fn file_read(to: *mut u8);
    /// The movie wants a page opened.
    fn open_url(url: *const u8, len: usize);
}

fn say(kind: u32, s: &str) {
    unsafe { log(kind, s.as_ptr(), s.len()) }
}

/// What Ruffle notes down as an error while the movie plays, for the log: above
/// all the errors that a movie's own program doesn't catch. The same one again
/// and again is said once.
struct Notes(Mutex<String>);

impl tracing::Subscriber for Notes {
    fn enabled(&self, m: &tracing::Metadata<'_>) -> bool {
        m.is_event() && *m.level() == tracing::Level::ERROR
    }
    fn max_level_hint(&self) -> Option<tracing::level_filters::LevelFilter> {
        Some(tracing::level_filters::LevelFilter::ERROR)
    }
    fn new_span(&self, _: &tracing::span::Attributes<'_>) -> tracing::span::Id {
        tracing::span::Id::from_u64(1)
    }
    fn record(&self, _: &tracing::span::Id, _: &tracing::span::Record<'_>) {}
    fn record_follows_from(&self, _: &tracing::span::Id, _: &tracing::span::Id) {}
    fn event(&self, e: &tracing::Event<'_>) {
        struct Text(String);
        impl tracing::field::Visit for Text {
            fn record_debug(&mut self, f: &tracing::field::Field, v: &dyn std::fmt::Debug) {
                if f.name() == "message" {
                    self.0 = format!("{v:?}");
                }
            }
        }
        let mut t = Text(String::new());
        e.record(&mut t);
        if let Ok(mut last) = self.0.try_lock()
            && *last != t.0
        {
            say(1, &t.0);
            *last = t.0;
        }
    }
    fn enter(&self, _: &tracing::span::Id) {}
    fn exit(&self, _: &tracing::span::Id) {}
}

fn host_file(url: &str) -> Option<Vec<u8>> {
    let n = unsafe { file_size(url.as_ptr(), url.len()) };
    let n = usize::try_from(n).ok()?;
    let mut b = vec![0u8; n];
    unsafe { file_read(b.as_mut_ptr()) };
    Some(b)
}

struct Log;

impl LogBackend for Log {
    fn avm_trace(&self, m: &str) {
        say(0, m);
    }

    fn avm_warning(&self, m: &str) {
        say(1, m);
    }
}

const RATE: u32 = 32000;

struct Audio {
    mixer: AudioMixer,
}

impl AudioBackend for Audio {
    impl_audio_mixer_backend!(mixer);
    fn play(&mut self) {}
    fn pause(&mut self) {}
}

#[derive(Default)]
struct Saves {
    map: BTreeMap<String, Vec<u8>>,
    changed: bool,
}

struct Storage(Rc<RefCell<Saves>>);

impl StorageBackend for Storage {
    fn get(&self, name: &str) -> Option<Vec<u8>> {
        self.0.borrow().map.get(name).cloned()
    }

    fn put(&mut self, name: &str, value: &[u8]) -> bool {
        let mut s = self.0.borrow_mut();
        if s.map.get(name).map(Vec::as_slice) != Some(value) {
            s.map.insert(name.into(), value.into());
            s.changed = true;
        }
        true
    }

    fn remove_key(&mut self, name: &str) {
        let mut s = self.0.borrow_mut();
        s.changed |= s.map.remove(name).is_some();
    }
}

type Task = OwnedFuture<(), Error>;

struct Navigator {
    base: Url,
    tasks: Rc<RefCell<Vec<Task>>>,
}

struct Response {
    url: String,
    body: Option<Vec<u8>>,
    len: u64,
}

impl SuccessResponse for Response {
    fn url(&self) -> Cow<'_, str> {
        Cow::Borrowed(&self.url)
    }

    fn set_url(&mut self, url: String) {
        self.url = url;
    }

    fn body(mut self: Box<Self>) -> OwnedFuture<Vec<u8>, Error> {
        let b = self.body.take().unwrap_or_default();
        Box::pin(async move { Ok(b) })
    }

    fn text_encoding(&self) -> Option<&'static encoding_rs::Encoding> {
        None
    }

    fn status(&self) -> u16 {
        0
    }

    fn redirected(&self) -> bool {
        false
    }

    fn next_chunk(&mut self) -> OwnedFuture<Option<Vec<u8>>, Error> {
        let b = self.body.take().filter(|b| !b.is_empty());
        Box::pin(async move { Ok(b) })
    }

    fn expected_length(&self) -> Result<Option<u64>, Error> {
        Ok(Some(self.len))
    }
}

impl NavigatorBackend for Navigator {
    fn navigate_to_url(&self, url: &str, _target: &str, _vars: Option<(NavigationMethod, IndexMap<String, String>)>) {
        unsafe { open_url(url.as_ptr(), url.len()) }
    }

    fn fetch(&self, request: Request) -> OwnedFuture<Box<dyn SuccessResponse>, ErrorResponse> {
        let url = match self.resolve_url(request.url()) {
            Ok(u) => u.to_string(),
            Err(e) => {
                let url = request.url().to_string();
                return Box::pin(async move { Err(ErrorResponse { url, error: Error::FetchError(e.to_string()) }) });
            }
        };
        let body = host_file(&url);
        Box::pin(async move {
            match body {
                Some(b) => {
                    let len = b.len() as u64;
                    Ok(Box::new(Response { url, body: Some(b), len }) as Box<dyn SuccessResponse>)
                }
                None => {
                    say(1, &format!("not found: {url}"));
                    Err(ErrorResponse { url, error: Error::FetchError("not found".into()) })
                }
            }
        })
    }

    fn resolve_url(&self, url: &str) -> Result<Url, url::ParseError> {
        match Url::parse(url) {
            Err(url::ParseError::RelativeUrlWithoutBase) => self.base.join(url),
            r => r,
        }
    }

    fn spawn_future(&mut self, future: Task) {
        self.tasks.borrow_mut().push(future);
    }

    fn pre_process_url(&self, url: Url) -> Url {
        url
    }

    fn connect_socket(
        &mut self,
        _host: String,
        _port: u16,
        _timeout: Duration,
        handle: SocketHandle,
        _receiver: async_channel::Receiver<Vec<u8>>,
        sender: async_channel::Sender<SocketAction>,
    ) {
        // no network
        let _ = sender.try_send(SocketAction::Connect(handle, ConnectionState::Failed));
    }
}

/// What the movie wants the mouse pointer to be. Everything else a player's
/// window could offer it (dialogs, the clipboard, fonts of the system) is left
/// out.
#[derive(Clone, Copy)]
struct Pointer {
    hidden: bool,
    shape: MouseCursor,
}

struct Ui(Rc<Cell<Pointer>>);

impl UiBackend for Ui {
    fn mouse_visible(&self) -> bool {
        !self.0.get().hidden
    }

    fn set_mouse_visible(&mut self, visible: bool) {
        self.0.update(|p| Pointer { hidden: !visible, ..p });
    }

    fn set_mouse_cursor(&mut self, shape: MouseCursor) {
        self.0.update(|p| Pointer { shape, ..p });
    }

    fn clipboard_content(&mut self) -> String {
        String::new()
    }

    fn set_clipboard_content(&mut self, _content: String) {}

    fn set_fullscreen(&mut self, _is_full: bool) -> Result<(), FullscreenError> {
        Ok(())
    }

    fn display_root_movie_download_failed_message(&self, _invalid_swf: bool, _fetched_error: String) {}

    fn message(&self, message: &str) {
        say(1, message);
    }

    fn open_virtual_keyboard(&self) {}

    fn close_virtual_keyboard(&self) {}

    fn language(&self) -> LanguageIdentifier {
        US_ENGLISH.clone()
    }

    fn display_unsupported_video(&self, _url: Url) {}

    fn load_device_font(&self, _query: &FontQuery, _register: &mut dyn FnMut(FontDefinition)) {}

    fn sort_device_fonts(&self, _query: &FontQuery, _register: &mut dyn FnMut(FontDefinition)) -> Vec<FontQuery> {
        Vec::new()
    }

    fn display_file_open_dialog(&mut self, _filters: Vec<FileFilter>) -> Option<DialogResultFuture> {
        None
    }

    fn display_file_open_dialog_multiple(&mut self, _filters: Vec<FileFilter>) -> Option<MultiDialogResultFuture> {
        None
    }

    fn display_file_save_dialog(&mut self, _file_name: String, _title: String) -> Option<DialogResultFuture> {
        None
    }

    fn close_file_dialog(&mut self) {}
}

struct Host {
    pointer: Rc<Cell<Pointer>>,
    player: Arc<Mutex<Player>>,
    tasks: Rc<RefCell<Vec<Task>>>,
    saves: Rc<RefCell<Saves>>,
    fps: f64,
    pcm: Vec<i16>,
    text: Vec<u8>,
    mouse: (f64, f64),
}

thread_local! {
    static HOST: RefCell<Option<Host>> = const { RefCell::new(None) };
    static SAVED: Rc<RefCell<Saves>> = Rc::default();
}

fn with<R>(f: impl FnOnce(&mut Host) -> R) -> R {
    HOST.with(|h| f(h.borrow_mut().as_mut().expect("no movie is loaded")))
}

fn event(e: PlayerEvent) {
    with(|h| {
        h.player.lock().expect("one thread").handle_event(e);
    });
}

impl Host {
    /// Lets loads and the like go on, until none can.
    fn run_tasks(&mut self) {
        let mut cx = std::task::Context::from_waker(std::task::Waker::noop());
        for _ in 0..64 {
            let list = std::mem::take(&mut *self.tasks.borrow_mut());
            let n = list.len();
            if n == 0 {
                return;
            }
            let mut waiting = Vec::new();
            for mut t in list {
                match t.as_mut().poll(&mut cx) {
                    std::task::Poll::Pending => waiting.push(t),
                    std::task::Poll::Ready(Err(e)) => say(1, &e.to_string()),
                    std::task::Poll::Ready(Ok(())) => {}
                }
            }
            let done = n - waiting.len();
            let mut all = self.tasks.borrow_mut();
            let fresh = all.len();
            waiting.append(&mut all);
            *all = waiting;
            if done == 0 && fresh == 0 {
                return;
            }
        }
    }
}

unsafe fn take(at: *mut u8, len: usize) -> Vec<u8> {
    // SAFETY: the host fills what hopper_alloc gave it, once
    unsafe { Vec::from_raw_parts(at, len, len) }
}

/// Room for the host to put `len` bytes; the call they are for takes them.
#[unsafe(no_mangle)]
pub extern "C" fn hopper_alloc(len: usize) -> *mut u8 {
    let mut v = std::mem::ManuallyDrop::new(vec![0u8; len].into_boxed_slice());
    v.as_mut_ptr()
}

/// A save from an earlier run; before the movie is loaded.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn hopper_put_save(name: *mut u8, name_len: usize, data: *mut u8, len: usize) {
    let (name, data) = unsafe { (take(name, name_len), take(data, len)) };
    let name = String::from_utf8_lossy(&name).into_owned();
    SAVED.with(|s| s.borrow_mut().map.insert(name, data));
}

/// Starts a movie. `params` holds "name=value" lines (FlashVars). `scale`
/// is how many pixels one of the movie's pixels gets each way.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn hopper_load(
    swf: *mut u8,
    swf_len: usize,
    url: *mut u8,
    url_len: usize,
    params: *mut u8,
    params_len: usize,
    scale: f64,
) -> i32 {
    std::panic::set_hook(Box::new(|p| say(2, &p.to_string())));
    let _ = tracing::subscriber::set_global_default(Notes(Mutex::default()));
    let (swf, url, params) = unsafe { (take(swf, swf_len), take(url, url_len), take(params, params_len)) };
    let url = String::from_utf8_lossy(&url).into_owned();
    let mut movie = match SwfMovieData::from_data(&swf, url.clone(), None, None) {
        Ok(m) => m,
        Err(e) => {
            say(2, &e.to_string());
            return -1;
        }
    };
    drop(swf);
    let params = String::from_utf8_lossy(&params).into_owned();
    movie.append_parameters(params.lines().filter_map(|l| l.split_once('=')).map(|(k, v)| (k.to_string(), v.to_string())));
    let Ok(base) = Url::parse(&url) else {
        say(2, "the movie's address makes no sense");
        return -1;
    };
    // Old games read one digit of the version, and take 32 for 3.
    ruffle_core::system_properties::SHOWN.set((movie.version() <= 8).then_some("9,0,124,0"));
    let fps = movie.frame_rate().to_f64();
    let (w, h) = (movie.width().to_pixels(), movie.height().to_pixels());
    let (w, h) = ((w * scale).round().clamp(1.0, 4096.0) as u32, (h * scale).round().clamp(1.0, 4096.0) as u32);
    let tasks = Rc::new(RefCell::new(Vec::new()));
    let saves = SAVED.with(Rc::clone);
    let pointer = Rc::new(Cell::new(Pointer { hidden: false, shape: MouseCursor::Arrow }));
    let player = PlayerBuilder::new()
        .with_ui(Ui(pointer.clone()))
        .with_renderer(soft::SoftRenderer::new(w, h))
        .with_audio(Audio { mixer: AudioMixer::new(2, RATE) })
        .with_video(ruffle_video_software::backend::SoftwareVideoBackend::new())
        .with_log(Log)
        .with_storage(Box::new(Storage(saves.clone())))
        .with_navigator(Navigator { base, tasks: tasks.clone() })
        .with_viewport_dimensions(w, h, scale)
        .with_scale_mode(StageScaleMode::ShowAll, false)
        .with_letterbox(Letterbox::On)
        .with_tick_mode(TickMode::ConstantRate)
        .with_max_execution_duration(Duration::from_secs(2))
        .with_autoplay(true)
        .with_movie(movie)
        .build();
    let mut host = Host { pointer, player, tasks, saves, fps, pcm: Vec::new(), text: Vec::new(), mouse: (0.0, 0.0) };
    host.run_tasks();
    HOST.with(|h| *h.borrow_mut() = Some(host));
    event(PlayerEvent::FocusGained);
    0
}

/// Runs `ms` milliseconds of the movie.
#[unsafe(no_mangle)]
pub extern "C" fn hopper_tick(ms: f64) {
    with(|h| {
        h.run_tasks();
        h.player.lock().expect("one thread").tick(FloatDuration::from_millis(ms));
        h.run_tasks();
    });
}

/// Draws the picture if it changed: 1 if it did.
#[unsafe(no_mangle)]
pub extern "C" fn hopper_render(always: i32) -> i32 {
    with(|h| {
        let mut p = h.player.lock().expect("one thread");
        if always != 0 || p.needs_render() {
            p.render();
            return 1;
        }
        0
    })
}

fn frame<R>(f: impl FnOnce(&[u32], u32, u32) -> R) -> Option<R> {
    with(|h| {
        let p = h.player.lock().expect("one thread");
        let r: &soft::SoftRenderer = <dyn Any>::downcast_ref(p.renderer()).expect("the renderer");
        r.frame().map(|(px, w, h)| f(px, w, h))
    })
}

/// Where the newest picture lies (RGBA), or 0 before there is one.
#[unsafe(no_mangle)]
pub extern "C" fn hopper_pixels() -> *const u32 {
    frame(|px, _, _| px.as_ptr()).unwrap_or(std::ptr::null())
}

/// The picture's size: the width times 65536, and the height.
#[unsafe(no_mangle)]
pub extern "C" fn hopper_size() -> u32 {
    with(|h| {
        let d = h.player.lock().expect("one thread").renderer().viewport_dimensions();
        d.width << 16 | d.height
    })
}

#[unsafe(no_mangle)]
pub extern "C" fn hopper_fps() -> f64 {
    with(|h| h.fps)
}

/// The next `frames` samples of sound (32 kHz, 16-bit, stereo).
#[unsafe(no_mangle)]
pub extern "C" fn hopper_audio(frames: usize) -> *const i16 {
    with(|h| {
        h.pcm.clear();
        h.pcm.resize(frames * 2, 0);
        let mut p = h.player.lock().expect("one thread");
        let a: &mut Audio = <dyn Any>::downcast_mut(p.audio_mut()).expect("the sound");
        a.mixer.mix(&mut h.pcm);
        h.pcm.as_ptr()
    })
}

#[unsafe(no_mangle)]
pub extern "C" fn hopper_mouse_move(x: f64, y: f64) {
    with(|h| h.mouse = (x, y));
    event(PlayerEvent::MouseMove { x, y });
}

/// button: 0 left, 1 middle, 2 right
#[unsafe(no_mangle)]
pub extern "C" fn hopper_mouse_button(button: i32, down: i32) {
    let (x, y) = with(|h| h.mouse);
    let button = match button {
        1 => MouseButton::Middle,
        2 => MouseButton::Right,
        _ => MouseButton::Left,
    };
    event(if down != 0 {
        PlayerEvent::MouseDown { x, y, button, index: None }
    } else {
        PlayerEvent::MouseUp { x, y, button }
    });
}

#[unsafe(no_mangle)]
pub extern "C" fn hopper_mouse_leave() {
    event(PlayerEvent::MouseLeave);
}

#[unsafe(no_mangle)]
pub extern "C" fn hopper_wheel(lines: f64) {
    event(PlayerEvent::MouseWheel { delta: MouseWheelDelta::Lines(lines) });
}

/// A key by Flash's own number for it (Key.LEFT is 37, letters are capitals).
#[unsafe(no_mangle)]
pub extern "C" fn hopper_key(code: u32, down: i32) {
    let Some(key) = describe_key(code) else { return };
    if down == 0 {
        event(PlayerEvent::KeyUp { key });
        return;
    }
    event(PlayerEvent::KeyDown { key });
    let control = match code {
        8 => TextControlCode::Backspace,
        13 => TextControlCode::Enter,
        37 => TextControlCode::MoveLeft,
        39 => TextControlCode::MoveRight,
        46 => TextControlCode::Delete,
        _ => return,
    };
    event(PlayerEvent::TextControl { code: control });
}

/// A character typed into a text field.
#[unsafe(no_mangle)]
pub extern "C" fn hopper_text(c: u32) {
    if let Some(codepoint) = char::from_u32(c).filter(|c| !c.is_control()) {
        event(PlayerEvent::TextInput { codepoint });
    }
}

fn describe_key(code: u32) -> Option<KeyDescriptor> {
    use {LogicalKey as L, NamedKey as N, PhysicalKey as P};
    let mut key_location = KeyLocation::Standard;
    let letters = [
        P::KeyA, P::KeyB, P::KeyC, P::KeyD, P::KeyE, P::KeyF, P::KeyG, P::KeyH, P::KeyI, P::KeyJ, P::KeyK, P::KeyL, P::KeyM, P::KeyN,
        P::KeyO, P::KeyP, P::KeyQ, P::KeyR, P::KeyS, P::KeyT, P::KeyU, P::KeyV, P::KeyW, P::KeyX, P::KeyY, P::KeyZ,
    ];
    let digits = [P::Digit0, P::Digit1, P::Digit2, P::Digit3, P::Digit4, P::Digit5, P::Digit6, P::Digit7, P::Digit8, P::Digit9];
    let pad = [P::Numpad0, P::Numpad1, P::Numpad2, P::Numpad3, P::Numpad4, P::Numpad5, P::Numpad6, P::Numpad7, P::Numpad8, P::Numpad9];
    let digit = |n: u32| L::Character(char::from(b'0' + n as u8));
    let (physical_key, logical_key) = match code {
        65..=90 => (letters[code as usize - 65], L::Character(char::from(code as u8 + 32))),
        48..=57 => (digits[code as usize - 48], digit(code - 48)),
        96..=105 => {
            key_location = KeyLocation::Numpad;
            (pad[code as usize - 96], digit(code - 96))
        }
        37 => (P::ArrowLeft, L::Named(N::ArrowLeft)),
        38 => (P::ArrowUp, L::Named(N::ArrowUp)),
        39 => (P::ArrowRight, L::Named(N::ArrowRight)),
        40 => (P::ArrowDown, L::Named(N::ArrowDown)),
        8 => (P::Backspace, L::Named(N::Backspace)),
        9 => (P::Tab, L::Named(N::Tab)),
        13 => (P::Enter, L::Named(N::Enter)),
        16 => {
            key_location = KeyLocation::Left;
            (P::ShiftLeft, L::Named(N::Shift))
        }
        17 => {
            key_location = KeyLocation::Left;
            (P::ControlLeft, L::Named(N::Control))
        }
        20 => (P::CapsLock, L::Named(N::CapsLock)),
        27 => (P::Escape, L::Named(N::Escape)),
        32 => (P::Space, L::Character(' ')),
        33 => (P::PageUp, L::Named(N::PageUp)),
        34 => (P::PageDown, L::Named(N::PageDown)),
        35 => (P::End, L::Named(N::End)),
        36 => (P::Home, L::Named(N::Home)),
        45 => (P::Insert, L::Named(N::Insert)),
        46 => (P::Delete, L::Named(N::Delete)),
        112 => (P::F1, L::Named(N::F1)),
        113 => (P::F2, L::Named(N::F2)),
        114 => (P::F3, L::Named(N::F3)),
        115 => (P::F4, L::Named(N::F4)),
        116 => (P::F5, L::Named(N::F5)),
        117 => (P::F6, L::Named(N::F6)),
        118 => (P::F7, L::Named(N::F7)),
        119 => (P::F8, L::Named(N::F8)),
        120 => (P::F9, L::Named(N::F9)),
        186 => (P::Semicolon, L::Character(';')),
        187 => (P::Equal, L::Character('=')),
        188 => (P::Comma, L::Character(',')),
        189 => (P::Minus, L::Character('-')),
        190 => (P::Period, L::Character('.')),
        191 => (P::Slash, L::Character('/')),
        192 => (P::Backquote, L::Character('`')),
        219 => (P::BracketLeft, L::Character('[')),
        220 => (P::Backslash, L::Character('\\')),
        221 => (P::BracketRight, L::Character(']')),
        222 => (P::Quote, L::Character('\'')),
        _ => return None,
    };
    Some(KeyDescriptor { physical_key, logical_key, key_location })
}

fn give(h: &mut Host, b: Vec<u8>) -> u64 {
    h.text = b;
    (h.text.as_ptr() as u64) << 32 | h.text.len() as u64
}

/// The mouse pointer: 0 none, 1 an arrow, 2 a hand, 3 for text.
#[unsafe(no_mangle)]
pub extern "C" fn hopper_pointer() -> i32 {
    with(|h| match h.pointer.get() {
        Pointer { hidden: true, .. } => 0,
        Pointer { shape: MouseCursor::Hand | MouseCursor::Grab, .. } => 2,
        Pointer { shape: MouseCursor::IBeam, .. } => 3,
        _ => 1,
    })
}

/// What is on the stage (look.rs), as hopper_saves answers.
#[unsafe(no_mangle)]
pub extern "C" fn hopper_stage() -> u64 {
    with(|h| {
        let s = look::stage(&mut h.player.lock().expect("one thread"));
        give(h, s.into_bytes())
    })
}

/// The values of variables (look.rs), as hopper_saves answers.
#[unsafe(no_mangle)]
pub unsafe extern "C" fn hopper_values(paths: *mut u8, len: usize) -> u64 {
    let paths = unsafe { take(paths, len) };
    with(|h| {
        let s = look::values(&mut h.player.lock().expect("one thread"), &String::from_utf8_lossy(&paths));
        give(h, s.into_bytes())
    })
}

/// The movie's saves if they changed since last asked (0 if not): for each,
/// the lengths of its name and of its data (four bytes each), then both.
/// Answers the place times 2^32, and the length. `flush` first has the
/// movie write out what it still holds.
#[unsafe(no_mangle)]
pub extern "C" fn hopper_saves(flush: i32) -> u64 {
    with(|h| {
        if flush != 0 {
            h.player.lock().expect("one thread").flush_shared_objects();
        }
        let mut out = Vec::new();
        {
            let mut s = h.saves.borrow_mut();
            if !s.changed {
                return 0;
            }
            s.changed = false;
            for (k, v) in &s.map {
                out.extend((k.len() as u32).to_le_bytes());
                out.extend((v.len() as u32).to_le_bytes());
                out.extend(k.as_bytes());
                out.extend(v);
            }
        }
        give(h, out)
    })
}
