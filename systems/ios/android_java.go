package ios

import (
	"encoding/json"
	"math"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// The Java classes Android apps' native code reaches through JNI, as far
// as Unity's player needs them: the activity (a Context), files and
// folders, the display, preferences, Build and Locale.

// The emulated tablet's screen (landscape), like a 7-inch tablet of 2015
// at a lower resolution: every pixel is drawn in software, and 960×600
// takes about half the time of 1280×800 while still looking sharp once
// scaled up.
const (
	androidW   = 960
	androidH   = 600
	androidDPI = 160
)

// javaStatics are static fields' values: numbers, or strings.
var javaStatics = map[string]any{
	"android/content/Context.WINDOW_SERVICE":                  "window",
	"android/content/Context.LOCATION_SERVICE":                "location",
	"android/content/Context.AUDIO_SERVICE":                   "audio",
	"android/content/Context.SENSOR_SERVICE":                  "sensor",
	"android/content/Context.CONNECTIVITY_SERVICE":            "connectivity",
	"android/content/Context.VIBRATOR_SERVICE":                "vibrator",
	"android/content/Context.INPUT_METHOD_SERVICE":            "input_method",
	"android/content/Context.TELEPHONY_SERVICE":               "phone",
	"android/content/Context.ACTIVITY_SERVICE":                "activity",
	"android/content/Context.BLUETOOTH_SERVICE":               "bluetooth",
	"android/content/Context.MODE_PRIVATE":                    int32(0),
	"android/os/Build.MODEL":                                  "Nexus 7",
	"android/os/Build.MANUFACTURER":                           "asus",
	"android/os/Build.BRAND":                                  "google",
	"android/os/Build.DEVICE":                                 "flo",
	"android/os/Build.PRODUCT":                                "razor",
	"android/os/Build.HARDWARE":                               "flo",
	"android/os/Build.BOARD":                                  "flo",
	"android/os/Build.FINGERPRINT":                            "google/razor/flo:4.4.4/KTU84P/1227136:user/release-keys",
	"android/os/Build.CPU_ABI":                                "armeabi-v7a",
	"android/os/Build.CPU_ABI2":                               "armeabi",
	"android/os/Build.SERIAL":                                 "0123456789abcdef",
	"android/os/Build.ID":                                     "KTU84P",
	"android/os/Build.TAGS":                                   "release-keys",
	"android/os/Build$VERSION.SDK_INT":                        int32(19),
	"android/os/Build$VERSION.RELEASE":                        "4.4.4",
	"android/os/Build$VERSION.INCREMENTAL":                    "1227136",
	"android/os/Build$VERSION.CODENAME":                       "REL",
	"android/os/Build$VERSION.SDK":                            "19",
	"android/provider/Settings$Secure.ANDROID_ID":             "android_id",
	"android/view/MotionEvent.ACTION_DOWN":                    int32(0),
	"android/content/res/Configuration.ORIENTATION_LANDSCAPE": int32(2),
}

// javaObjFields are instance fields of Go-made objects, by class.
func displayMetrics(o *jobj) {
	o.fields = map[string]any{
		"widthPixels": uint64(androidW), "heightPixels": uint64(androidH), "densityDpi": uint64(androidDPI),
		"density":       uint64(math.Float32bits(float32(androidDPI) / 160)),
		"scaledDensity": uint64(math.Float32bits(float32(androidDPI) / 160)),
		"xdpi":          uint64(math.Float32bits(androidDPI)), "ydpi": uint64(math.Float32bits(androidDPI)),
	}
}

func init() {
	javaSupers["com/unity3d/player/UnityPlayerActivity"] = "android/app/Activity"
	javaSupers["com/unity3d/player/UnityPlayerNativeActivity"] = "android/app/Activity"
	javaSupers["android/app/Activity"] = "android/content/Context"
	javaSupers["android/app/Application"] = "android/content/Context"
	javaSupers["java/lang/String"] = "java/lang/Object"

	jm := javaMethods
	str := func(f func(c *jcall) string) func(c *jcall) uint64 {
		return func(c *jcall) uint64 { return c.Str2(f(c)) }
	}
	obj := func(cls string) func(c *jcall) uint64 {
		return func(c *jcall) uint64 { return c.New(&jobj{cls: cls}) }
	}
	file := func(c *jcall, p string) uint64 {
		c.m.mkdir(p)
		return c.New(&jobj{cls: "java/io/File", val: p})
	}
	app := func(c *jcall) *AndroidApp { return c.m.Android }
	ctx := []string{"android/content/Context", "android/app/Activity", "com/unity3d/player/UnityPlayerActivity", "android/app/Application", "android/content/ContextWrapper"}
	for _, k := range ctx {
		jm[k+".getPackageName()Ljava/lang/String;"] = str(func(c *jcall) string { return app(c).Package })
		jm[k+".getPackageCodePath()Ljava/lang/String;"] = str(func(c *jcall) string { return app(c).apkPath() })
		jm[k+".getPackageResourcePath()Ljava/lang/String;"] = str(func(c *jcall) string { return app(c).apkPath() })
		jm[k+".getFilesDir()Ljava/io/File;"] = func(c *jcall) uint64 { return file(c, app(c).dataDir()+"/files") }
		jm[k+".getCacheDir()Ljava/io/File;"] = func(c *jcall) uint64 { return file(c, app(c).cacheDir()) }
		jm[k+".getExternalFilesDir(Ljava/lang/String;)Ljava/io/File;"] = func(c *jcall) uint64 { return file(c, app(c).extDir()+"/files") }
		jm[k+".getExternalCacheDir()Ljava/io/File;"] = func(c *jcall) uint64 { return file(c, app(c).extDir()+"/cache") }
		jm[k+".getObbDir()Ljava/io/File;"] = func(c *jcall) uint64 { return c.New(&jobj{cls: "java/io/File", val: app(c).obbDir()}) }
		jm[k+".getApplicationInfo()Landroid/content/pm/ApplicationInfo;"] = func(c *jcall) uint64 {
			a := app(c)
			o := &jobj{cls: "android/content/pm/ApplicationInfo", fields: map[string]any{
				"sourceDir": c.Str2(a.apkPath()), "publicSourceDir": c.Str2(a.apkPath()), "dataDir": c.Str2(a.dataDir()),
				"nativeLibraryDir": c.Str2(a.libDir()), "packageName": c.Str2(a.Package), "targetSdkVersion": uint64(19),
				"flags": uint64(0)}}
			return c.New(o)
		}
		jm[k+".getApplicationContext()Landroid/content/Context;"] = func(c *jcall) uint64 { return c.New(c.this) }
		jm[k+".getApplication()Landroid/app/Application;"] = func(c *jcall) uint64 { return c.New(c.this) }
		jm[k+".getResources()Landroid/content/res/Resources;"] = obj("android/content/res/Resources")
		jm[k+".getAssets()Landroid/content/res/AssetManager;"] = obj("android/content/res/AssetManager")
		jm[k+".getContentResolver()Landroid/content/ContentResolver;"] = obj("android/content/ContentResolver")
		jm[k+".getPackageManager()Landroid/content/pm/PackageManager;"] = obj("android/content/pm/PackageManager")
		jm[k+".getWindowManager()Landroid/view/WindowManager;"] = obj("android/view/WindowManager")
		jm[k+".getWindow()Landroid/view/Window;"] = obj("android/view/Window")
		jm[k+".getIntent()Landroid/content/Intent;"] = obj("android/content/Intent")
		jm[k+".getSystemService(Ljava/lang/String;)Ljava/lang/Object;"] = func(c *jcall) uint64 {
			cls := map[string]string{"window": "android/view/WindowManager", "audio": "android/media/AudioManager",
				"sensor": "android/hardware/SensorManager", "activity": "android/app/ActivityManager",
				"connectivity": "android/net/ConnectivityManager", "vibrator": "android/os/Vibrator",
				"input_method": "android/view/inputmethod/InputMethodManager"}[c.Str(0)]
			if cls == "" {
				return 0
			}
			return c.New(&jobj{cls: cls})
		}
		jm[k+".getSharedPreferences(Ljava/lang/String;I)Landroid/content/SharedPreferences;"] = func(c *jcall) uint64 {
			return c.New(c.m.prefs(c.Str(0)))
		}
		jm[k+".getRequestedOrientation()I"] = func(c *jcall) uint64 { return 0 } // landscape
		jm[k+".isFinishing()Z"] = func(c *jcall) uint64 { return 0 }
		jm[k+".checkCallingOrSelfPermission(Ljava/lang/String;)I"] = func(c *jcall) uint64 { return 0 }
		jm[k+".checkSelfPermission(Ljava/lang/String;)I"] = func(c *jcall) uint64 { return 0 }
	}
	jm["android/app/Activity.getPreferences(I)Landroid/content/SharedPreferences;"] = func(c *jcall) uint64 { return c.New(c.m.prefs("activity")) }

	// dialogs: what they say goes to the log
	ad := "android/app/AlertDialog$Builder"
	self := func(c *jcall) uint64 { return c.New(c.this) }
	for _, n := range []string{"setTitle", "setMessage"} {
		n := n
		jm[ad+"."+n+"(Ljava/lang/CharSequence;)L"+ad+";"] = func(c *jcall) uint64 {
			c.m.Log("android: dialog %s: %s (lr %#x)", n[3:], c.Str(0), c.m.CPU.R[14])
			return self(c)
		}
	}
	jm[ad+".setCancelable(Z)L"+ad+";"] = self
	jm[ad+".setPositiveButton(Ljava/lang/CharSequence;Landroid/content/DialogInterface$OnClickListener;)L"+ad+";"] = self
	jm[ad+".setNegativeButton(Ljava/lang/CharSequence;Landroid/content/DialogInterface$OnClickListener;)L"+ad+";"] = self
	jm[ad+".create()Landroid/app/AlertDialog;"] = obj("android/app/AlertDialog")

	// files
	jm["java/io/File.getPath()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2(c.this.val.(string)) }
	jm["java/io/File.getAbsolutePath()Ljava/lang/String;"] = jm["java/io/File.getPath()Ljava/lang/String;"]
	jm["java/io/File.getCanonicalPath()Ljava/lang/String;"] = jm["java/io/File.getPath()Ljava/lang/String;"]
	jm["java/io/File.toString()Ljava/lang/String;"] = jm["java/io/File.getPath()Ljava/lang/String;"]
	jm["java/io/File.getName()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2(path.Base(c.this.val.(string))) }
	jm["java/io/File.exists()Z"] = func(c *jcall) uint64 { ok, _, _, _ := c.m.stat(c.this.val.(string)); return uint64(b2u(ok)) }
	jm["java/io/File.isDirectory()Z"] = func(c *jcall) uint64 { _, d, _, _ := c.m.stat(c.this.val.(string)); return uint64(b2u(d)) }
	jm["java/io/File.mkdirs()Z"] = func(c *jcall) uint64 { return uint64(b2u(c.m.mkdir(c.this.val.(string)) == nil)) }
	jm["java/io/File.canRead()Z"] = func(c *jcall) uint64 { return 1 }
	jm["java/io/File.canWrite()Z"] = func(c *jcall) uint64 { return 1 }
	jm["java/io/File.<init>(Ljava/lang/String;)V"] = func(c *jcall) uint64 { c.this.val = c.Str(0); return 0 }
	jm["java/io/File.<init>(Ljava/io/File;Ljava/lang/String;)V"] = func(c *jcall) uint64 {
		parent := ""
		if o := c.Obj(0); o != nil {
			parent, _ = o.val.(string)
		}
		c.this.val = path.Join(parent, c.Str(1))
		return 0
	}
	jm["android/os/Environment.getExternalStorageDirectory()Ljava/io/File;"] = func(c *jcall) uint64 { return c.New(&jobj{cls: "java/io/File", val: "/sdcard"}) }
	jm["android/os/Environment.getExternalStorageState()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("mounted") }
	jm["android/os/Environment.getDataDirectory()Ljava/io/File;"] = func(c *jcall) uint64 { return c.New(&jobj{cls: "java/io/File", val: "/data"}) }

	// the display
	jm["android/view/WindowManager.getDefaultDisplay()Landroid/view/Display;"] = obj("android/view/Display")
	jm["android/view/Display.getMetrics(Landroid/util/DisplayMetrics;)V"] = func(c *jcall) uint64 {
		if o := c.Obj(0); o != nil {
			displayMetrics(o)
		}
		return 0
	}
	jm["android/view/Display.getRealMetrics(Landroid/util/DisplayMetrics;)V"] = jm["android/view/Display.getMetrics(Landroid/util/DisplayMetrics;)V"]
	jm["android/view/Display.getRotation()I"] = func(c *jcall) uint64 { return 0 }
	jm["android/view/Display.getOrientation()I"] = func(c *jcall) uint64 { return 0 }
	jm["android/view/Display.getWidth()I"] = func(c *jcall) uint64 { return androidW }
	jm["android/view/Display.getHeight()I"] = func(c *jcall) uint64 { return androidH }
	jm["android/view/Display.getRefreshRate()F"] = func(c *jcall) uint64 { return uint64(math.Float32bits(60)) }
	jm["android/util/DisplayMetrics.<init>()V"] = func(c *jcall) uint64 { displayMetrics(c.this); return 0 }
	jm["android/content/res/Resources.getDisplayMetrics()Landroid/util/DisplayMetrics;"] = func(c *jcall) uint64 {
		o := &jobj{cls: "android/util/DisplayMetrics"}
		displayMetrics(o)
		return c.New(o)
	}
	jm["android/content/res/Resources.getConfiguration()Landroid/content/res/Configuration;"] = func(c *jcall) uint64 {
		return c.New(&jobj{cls: "android/content/res/Configuration", fields: map[string]any{
			"orientation": uint64(2), "screenLayout": uint64(0x13), "touchscreen": uint64(3), "keyboard": uint64(1),
			"densityDpi": uint64(androidDPI), "screenWidthDp": uint64(androidW * 160 / androidDPI), "screenHeightDp": uint64(androidH * 160 / androidDPI),
			"uiMode": uint64(0x11), "locale": c.New(&jobj{cls: "java/util/Locale", val: "en_US"})}})
	}

	// locale
	jm["java/util/Locale.getDefault()Ljava/util/Locale;"] = func(c *jcall) uint64 { return c.New(&jobj{cls: "java/util/Locale", val: "en_US"}) }
	jm["java/util/Locale.toString()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("en_US") }
	jm["java/util/Locale.getLanguage()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("en") }
	jm["java/util/Locale.getCountry()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("US") }
	jm["java/util/Locale.getISO3Language()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("eng") }
	jm["java/util/Locale.getISO3Country()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("USA") }

	// settings and identifiers
	jm["android/provider/Settings$Secure.getString(Landroid/content/ContentResolver;Ljava/lang/String;)Ljava/lang/String;"] = func(c *jcall) uint64 {
		if c.Str(1) == "android_id" {
			return c.Str2("9774d56d682e549c")
		}
		return 0
	}
	jm["android/provider/Settings$System.getInt(Landroid/content/ContentResolver;Ljava/lang/String;I)I"] = func(c *jcall) uint64 { return uint64(uint32(c.Int(2))) }
	jm["android/provider/Settings$System.getInt(Landroid/content/ContentResolver;Ljava/lang/String;)I"] = func(c *jcall) uint64 { return 1 }

	// java.lang
	jm["*.toString()Ljava/lang/String;"] = func(c *jcall) uint64 {
		if c.this != nil {
			if s, ok := c.this.val.(string); ok {
				return c.Str2(s)
			}
			return c.Str2(strings.ReplaceAll(c.this.cls, "/", ".") + "@1")
		}
		return 0
	}
	jm["*.hashCode()I"] = func(c *jcall) uint64 { return uint64(c.m.jni.ref(c.this)) }
	jm["*.equals(Ljava/lang/Object;)Z"] = func(c *jcall) uint64 { return uint64(b2u(c.Obj(0) == c.this)) }
	jm["*.getClass()Ljava/lang/Class;"] = func(c *jcall) uint64 {
		if c.this == nil {
			return 0
		}
		return uint64(c.m.jni.class(c.this.cls))
	}
	jm["java/lang/Class.getName()Ljava/lang/String;"] = func(c *jcall) uint64 {
		s, _ := c.this.val.(string)
		return c.Str2(strings.ReplaceAll(s, "/", "."))
	}
	jm["java/lang/Class.getSimpleName()Ljava/lang/String;"] = func(c *jcall) uint64 {
		s, _ := c.this.val.(string)
		return c.Str2(s[strings.LastIndexAny(s, "/$")+1:])
	}
	jm["java/lang/Class.forName(Ljava/lang/String;)Ljava/lang/Class;"] = func(c *jcall) uint64 {
		return uint64(c.m.jni.class(strings.ReplaceAll(c.Str(0), ".", "/")))
	}
	jm["java/lang/String.length()I"] = func(c *jcall) uint64 { s, _ := c.this.val.(string); return uint64(len([]rune(s))) }
	jm["java/lang/String.<init>([BLjava/lang/String;)V"] = func(c *jcall) uint64 {
		if o := c.Obj(0); o != nil {
			if a, ok := o.val.(jarray); ok {
				c.this.val = string(a.b)
			}
		}
		return 0
	}
	jm["java/lang/String.getBytes(Ljava/lang/String;)[B"] = func(c *jcall) uint64 {
		s, _ := c.this.val.(string)
		return c.New(&jobj{cls: "[B", val: jarray{[]byte(s), 1}})
	}
	jm["java/lang/String.getBytes()[B"] = jm["java/lang/String.getBytes(Ljava/lang/String;)[B"]
	jm["java/lang/Thread.currentThread()Ljava/lang/Thread;"] = obj("java/lang/Thread")
	jm["java/lang/Thread.getName()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("UnityMain") }
	jm["java/lang/System.currentTimeMillis()J"] = func(c *jcall) uint64 { return uint64(c.m.Now().UnixMilli()) }
	jm["java/lang/System.getProperty(Ljava/lang/String;)Ljava/lang/String;"] = func(c *jcall) uint64 {
		v := map[string]string{"java.vm.version": "1.6.0", "os.arch": "armv7l", "http.agent": "Dalvik/1.6.0 (Linux; U; Android 4.4.4; Nexus 7 Build/KTU84P)"}[c.Str(0)]
		if v == "" {
			return 0
		}
		return c.Str2(v)
	}
	jm["java/lang/Runtime.getRuntime()Ljava/lang/Runtime;"] = obj("java/lang/Runtime")
	jm["java/lang/Runtime.availableProcessors()I"] = func(c *jcall) uint64 { return uint64(c.m.cpus()) }
	jm["java/lang/Runtime.maxMemory()J"] = func(c *jcall) uint64 { return 512 << 20 }
	jm["java/lang/Runtime.totalMemory()J"] = func(c *jcall) uint64 { return 256 << 20 }
	jm["java/lang/Runtime.freeMemory()J"] = func(c *jcall) uint64 { return 128 << 20 }

	// the package manager
	jm["android/content/pm/PackageManager.getPackageInfo(Ljava/lang/String;I)Landroid/content/pm/PackageInfo;"] = func(c *jcall) uint64 {
		a := c.m.Android
		return c.New(&jobj{cls: "android/content/pm/PackageInfo", fields: map[string]any{
			"versionName": c.Str2(a.Version), "versionCode": uint64(a.VersionCode), "packageName": c.Str2(a.Package),
			"firstInstallTime": uint64(1420070400000), "lastUpdateTime": uint64(1420070400000)}})
	}
	jm["android/content/pm/PackageManager.getApplicationInfo(Ljava/lang/String;I)Landroid/content/pm/ApplicationInfo;"] = func(c *jcall) uint64 {
		return javaMethods["android/content/Context.getApplicationInfo()Landroid/content/pm/ApplicationInfo;"](c)
	}
	jm["android/content/pm/PackageManager.hasSystemFeature(Ljava/lang/String;)Z"] = func(c *jcall) uint64 {
		f := c.Str(0)
		if c.m.AndroidTV {
			// a TV box: a remote instead of a touch screen
			return uint64(b2u(strings.Contains(f, "leanback") || strings.Contains(f, "bluetooth")))
		}
		return uint64(b2u(strings.Contains(f, "touchscreen") || strings.Contains(f, "bluetooth")))
	}
	jm["android/content/pm/ApplicationInfo.loadLabel(Landroid/content/pm/PackageManager;)Ljava/lang/CharSequence;"] = func(c *jcall) uint64 {
		return c.Str2(c.m.Android.Name)
	}

	// shared preferences, kept as JSON in the app's storage
	for _, k := range []string{"android/content/SharedPreferences", "android/app/SharedPreferencesImpl"} {
		jm[k+".edit()Landroid/content/SharedPreferences$Editor;"] = func(c *jcall) uint64 {
			return c.New(&jobj{cls: "android/content/SharedPreferences$Editor", val: c.this})
		}
		get := func(c *jcall) any { return c.this.val.(*prefs).v[c.Str(0)] }
		jm[k+".contains(Ljava/lang/String;)Z"] = func(c *jcall) uint64 { return uint64(b2u(get(c) != nil)) }
		jm[k+".getString(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;"] = func(c *jcall) uint64 {
			if s, ok := get(c).(string); ok {
				return c.Str2(s)
			}
			return c.args[1]
		}
		jm[k+".getInt(Ljava/lang/String;I)I"] = func(c *jcall) uint64 {
			if f, ok := get(c).(float64); ok {
				return uint64(uint32(int32(f)))
			}
			return c.args[1]
		}
		jm[k+".getLong(Ljava/lang/String;J)J"] = func(c *jcall) uint64 {
			if f, ok := get(c).(float64); ok {
				return uint64(int64(f))
			}
			return c.args[1]
		}
		jm[k+".getFloat(Ljava/lang/String;F)F"] = func(c *jcall) uint64 {
			if f, ok := get(c).(float64); ok {
				return uint64(math.Float32bits(float32(f)))
			}
			return c.args[1]
		}
		jm[k+".getBoolean(Ljava/lang/String;Z)Z"] = func(c *jcall) uint64 {
			if b, ok := get(c).(bool); ok {
				return uint64(b2u(b))
			}
			return c.args[1]
		}
		jm[k+".getAll()Ljava/util/Map;"] = obj("java/util/HashMap")
	}
	ed := "android/content/SharedPreferences$Editor"
	put := func(c *jcall, v any) uint64 {
		p := c.this.val.(*jobj).val.(*prefs)
		p.v[c.Str(0)] = v
		p.dirty = true
		return c.New(c.this)
	}
	jm[ed+".putString(Ljava/lang/String;Ljava/lang/String;)Landroid/content/SharedPreferences$Editor;"] = func(c *jcall) uint64 { return put(c, c.Str(1)) }
	jm[ed+".putInt(Ljava/lang/String;I)Landroid/content/SharedPreferences$Editor;"] = func(c *jcall) uint64 { return put(c, float64(c.Int(1))) }
	jm[ed+".putLong(Ljava/lang/String;J)Landroid/content/SharedPreferences$Editor;"] = func(c *jcall) uint64 { return put(c, float64(int64(c.args[1]))) }
	jm[ed+".putFloat(Ljava/lang/String;F)Landroid/content/SharedPreferences$Editor;"] = func(c *jcall) uint64 { return put(c, float64(c.Float(1))) }
	jm[ed+".putBoolean(Ljava/lang/String;Z)Landroid/content/SharedPreferences$Editor;"] = func(c *jcall) uint64 { return put(c, c.Bool(1)) }
	jm[ed+".remove(Ljava/lang/String;)Landroid/content/SharedPreferences$Editor;"] = func(c *jcall) uint64 {
		p := c.this.val.(*jobj).val.(*prefs)
		delete(p.v, c.Str(0))
		p.dirty = true
		return c.New(c.this)
	}
	jm[ed+".clear()Landroid/content/SharedPreferences$Editor;"] = func(c *jcall) uint64 {
		p := c.this.val.(*jobj).val.(*prefs)
		p.v = map[string]any{}
		p.dirty = true
		return c.New(c.this)
	}
	commit := func(c *jcall) uint64 { c.this.val.(*jobj).val.(*prefs).save(); return 1 }
	jm[ed+".commit()Z"] = commit
	jm[ed+".apply()V"] = commit
}

// prefs is one SharedPreferences file.
type prefs struct {
	file  string
	v     map[string]any
	dirty bool
}

func (p *prefs) save() {
	if !p.dirty || p.file == "" {
		return
	}
	b, _ := json.MarshalIndent(p.v, "", " ")
	os.MkdirAll(filepath.Dir(p.file), 0o755)
	os.WriteFile(p.file, b, 0o644)
	p.dirty = false
}

// prefs gives the SharedPreferences object of a name (one per name).
func (m *Machine) prefs(name string) *jobj {
	k := "prefs:" + name
	if h, ok := m.jni.idIdx[k]; ok {
		return m.jni.obj(h)
	}
	p := &prefs{v: map[string]any{}}
	if m.StorageDir != "" {
		p.file = filepath.Join(m.StorageDir, "data", "shared_prefs", name+".json")
		if b, err := os.ReadFile(p.file); err == nil {
			json.Unmarshal(b, &p.v)
		}
	}
	o := &jobj{cls: "android/content/SharedPreferences", val: p}
	m.jni.idIdx[k] = m.jni.ref(o)
	return o
}

// jproxy is a Java object made by native code that implements Java
// interfaces (JNIBridge.newInterfaceProxy): calling one of its methods
// calls back into the app through JNIBridge.invoke.
type jproxy struct {
	ptr    uint64
	ifaces []uint32
	unity  bool // made by ReflectionHelper.newProxyInstance (C#'s AndroidJavaProxy)
}

// callJava calls a method of a Java object: one written in Go, or a proxy's
// method through native code. It returns the result.
func (m *Machine) callJava(o *jobj, iface, name, sig string, args ...uint32) uint32 {
	if o == nil {
		return 0
	}
	if p, ok := o.val.(jproxy); ok && p.unity {
		arr := m.jni.ref(&jobj{cls: "[Ljava/lang/Object;", val: append([]uint32(nil), args...)})
		r, _ := m.CallNative("com/unity3d/player/ReflectionHelper.nativeProxyInvoke(ILjava/lang/String;[Ljava/lang/Object;)Ljava/lang/Object;",
			0, uint32(p.ptr), m.jni.newString(name), arr)
		return r
	}
	if p, ok := o.val.(jproxy); ok {
		key := "bitter/jnibridge/JNIBridge.invoke(JLjava/lang/Class;Ljava/lang/reflect/Method;[Ljava/lang/Object;)Ljava/lang/Object;"
		meth := m.jni.ref(&jobj{cls: "java/lang/reflect/Method", val: &jmethod{cls: iface, name: name, sig: sig}})
		arr := m.jni.ref(&jobj{cls: "[Ljava/lang/Object;", val: append([]uint32(nil), args...)})
		// (env, class, long ptr in r2:r3, Class, Method, Object[])
		r, _ := m.CallNative(key, 0, uint32(p.ptr), uint32(p.ptr>>32), m.jni.class(iface), meth, arr)
		return r
	}
	mt := &jmethod{cls: o.cls, name: name, sig: sig}
	a := make([]uint64, len(args))
	for i, v := range args {
		a[i] = uint64(v)
	}
	return uint32(m.jni.invoke(m, mt, o, a))
}

// later runs Java work (a posted Runnable, a Handler's message) when the
// main thread next waits, as Android's own threads would.
func (m *Machine) javaLater(f func()) { m.javaQueue = append(m.javaQueue, f) }

// runJavaQueue runs the posted Java work; called from the main thread's waits.
func (m *Machine) runJavaQueue() {
	if m.inJavaQueue || len(m.javaQueue) == 0 {
		return
	}
	m.inJavaQueue = true
	defer func() { m.inJavaQueue = false }()
	q := m.javaQueue // what was posted before now: work it posts runs next time
	m.javaQueue = nil
	for _, f := range q {
		if m.Halt != "" {
			break
		}
		f()
	}
}

func init() {
	jm := javaMethods
	jm["bitter/jnibridge/JNIBridge.newInterfaceProxy(J[Ljava/lang/Class;)Ljava/lang/Object;"] = func(c *jcall) uint64 {
		var ifaces []uint32
		if o := c.Obj(1); o != nil {
			ifaces, _ = o.val.([]uint32)
		}
		cls := "bitter/jnibridge/Proxy"
		return c.New(&jobj{cls: cls, val: jproxy{ptr: c.args[0], ifaces: ifaces}})
	}
	jm["bitter/jnibridge/JNIBridge.disableInterfaceProxy(Ljava/lang/Object;)V"] = func(c *jcall) uint64 { return 0 }
	jm["java/lang/reflect/Method.getName()Ljava/lang/String;"] = func(c *jcall) uint64 {
		if mt, ok := c.this.val.(*jmethod); ok {
			return c.Str2(mt.name)
		}
		return 0
	}
	jm["java/lang/reflect/Method.getDeclaringClass()Ljava/lang/Class;"] = func(c *jcall) uint64 {
		if mt, ok := c.this.val.(*jmethod); ok {
			return uint64(c.m.jni.class(mt.cls))
		}
		return 0
	}
	// threads with loopers and handlers: their work runs when the main
	// thread next waits
	jm["android/os/HandlerThread.<init>(Ljava/lang/String;)V"] = func(c *jcall) uint64 { return 0 }
	// a Thread subclass written here (Unity's WWW) does its own start
	for _, name := range []string{"start()V", "isAlive()Z", "join()V", "interrupt()V"} {
		name := name
		jm["java/lang/Thread."+name] = func(c *jcall) uint64 {
			if c.this != nil && c.this.cls != "java/lang/Thread" {
				if f := javaMethods[c.this.cls+"."+name]; f != nil {
					return f(c)
				}
			}
			return 0
		}
	}
	jm["android/os/HandlerThread.getLooper()Landroid/os/Looper;"] = func(c *jcall) uint64 { return c.New(&jobj{cls: "android/os/Looper"}) }
	jm["android/os/HandlerThread.quit()Z"] = func(c *jcall) uint64 { return 1 }
	jm["android/os/Looper.getMainLooper()Landroid/os/Looper;"] = func(c *jcall) uint64 { return c.New(&jobj{cls: "android/os/Looper"}) }
	jm["android/os/Looper.myLooper()Landroid/os/Looper;"] = jm["android/os/Looper.getMainLooper()Landroid/os/Looper;"]
	jm["android/os/Handler.<init>(Landroid/os/Looper;Landroid/os/Handler$Callback;)V"] = func(c *jcall) uint64 {
		c.this.fields = map[string]any{"callback": c.args[1]}
		return 0
	}
	jm["android/os/Handler.<init>(Landroid/os/Looper;)V"] = func(c *jcall) uint64 { return 0 }
	jm["android/os/Handler.<init>()V"] = func(c *jcall) uint64 { return 0 }
	msg := func(c *jcall, what int32, obj uint64) uint64 {
		return c.New(&jobj{cls: "android/os/Message", fields: map[string]any{"what": uint64(uint32(what)), "obj": obj, "target": uint64(c.m.jni.ref(c.this))}})
	}
	jm["android/os/Handler.obtainMessage(I)Landroid/os/Message;"] = func(c *jcall) uint64 { return msg(c, c.Int(0), 0) }
	jm["android/os/Handler.obtainMessage(ILjava/lang/Object;)Landroid/os/Message;"] = func(c *jcall) uint64 { return msg(c, c.Int(0), c.args[1]) }
	jm["android/os/Handler.obtainMessage(IIILjava/lang/Object;)Landroid/os/Message;"] = func(c *jcall) uint64 {
		h := msg(c, c.Int(0), c.args[3])
		o := c.m.jni.obj(uint32(h))
		o.fields["arg1"], o.fields["arg2"] = c.args[1], c.args[2]
		return h
	}
	deliver := func(m *Machine, msgH uint32) {
		mo := m.jni.obj(msgH)
		if mo == nil {
			return
		}
		h := m.jni.obj(uint32(mo.fields["target"].(uint64)))
		if h == nil || h.fields == nil {
			return
		}
		cb, _ := h.fields["callback"].(uint64)
		if cb == 0 {
			return
		}
		m.javaLater(func() {
			m.callJava(m.jni.obj(uint32(cb)), "android/os/Handler$Callback", "handleMessage", "(Landroid/os/Message;)Z", msgH)
		})
	}
	jm["android/os/Message.sendToTarget()V"] = func(c *jcall) uint64 { deliver(c.m, c.m.jni.ref(c.this)); return 0 }
	jm["android/os/Handler.sendMessage(Landroid/os/Message;)Z"] = func(c *jcall) uint64 { deliver(c.m, uint32(c.args[0])); return 1 }
	run := func(c *jcall) uint64 {
		r := c.Obj(0)
		c.m.javaLater(func() { c.m.callJava(r, "java/lang/Runnable", "run", "()V") })
		return 1
	}
	jm["android/app/Activity.runOnUiThread(Ljava/lang/Runnable;)V"] = run
	jm["android/os/Handler.post(Ljava/lang/Runnable;)Z"] = run
	jm["android/view/View.post(Ljava/lang/Runnable;)Z"] = run
}

// javaTypeName gives a type descriptor as Java writes it ("I" -> "int",
// "Landroid/os/Message;" -> "android.os.Message", "[B" -> "byte[]").
func javaTypeName(d string) string {
	dims := 0
	for strings.HasPrefix(d, "[") {
		d, dims = d[1:], dims+1
	}
	n := map[string]string{"I": "int", "Z": "boolean", "B": "byte", "C": "char", "S": "short", "J": "long", "F": "float", "D": "double", "V": "void"}[d]
	if n == "" {
		n = strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(d, "L"), ";"), "/", ".")
	}
	return n + strings.Repeat("[]", dims)
}

// sigTypes splits a signature's parameters and gives its result.
func sigTypes(sig string) (params []string, ret string) {
	i := strings.IndexByte(sig, '(')
	j := strings.IndexByte(sig, ')')
	if i < 0 || j < i {
		return nil, "V"
	}
	p := sig[i+1 : j]
	for len(p) > 0 {
		k := 0
		for k < len(p) && p[k] == '[' {
			k++
		}
		if p[k] == 'L' {
			k = strings.IndexByte(p, ';')
		}
		params = append(params, p[:k+1])
		p = p[k+1:]
	}
	return params, sig[j+1:]
}

func init() {
	javaMethods["java/lang/reflect/Method.toString()Ljava/lang/String;"] = func(c *jcall) uint64 {
		if c.this == nil {
			return 0
		}
		mt, ok := c.this.val.(*jmethod)
		if !ok || mt == nil {
			return 0
		}
		ps, ret := sigTypes(mt.sig)
		var names []string
		for _, p := range ps {
			names = append(names, javaTypeName(p))
		}
		return c.Str2("public abstract " + javaTypeName(ret) + " " + javaTypeName("L"+mt.cls+";") + "." + mt.name + "(" + strings.Join(names, ",") + ")")
	}
}

func init() {
	jm := javaMethods
	// boxed values
	jm["java/lang/Boolean.<init>(Z)V"] = func(c *jcall) uint64 { c.this.val = c.Bool(0); return 0 }
	jm["java/lang/Boolean.booleanValue()Z"] = func(c *jcall) uint64 { b, _ := c.this.val.(bool); return uint64(b2u(b)) }
	jm["java/lang/Integer.<init>(I)V"] = func(c *jcall) uint64 { c.this.val = int64(c.Int(0)); return 0 }
	jm["java/lang/Integer.intValue()I"] = func(c *jcall) uint64 { v, _ := c.this.val.(int64); return uint64(uint32(v)) }
	jm["java/lang/Long.<init>(J)V"] = func(c *jcall) uint64 { c.this.val = int64(c.args[0]); return 0 }
	jm["java/lang/Long.longValue()J"] = func(c *jcall) uint64 { v, _ := c.this.val.(int64); return uint64(v) }
	jm["java/lang/Float.floatValue()F"] = func(c *jcall) uint64 { v, _ := c.this.val.(float32); return uint64(math.Float32bits(v)) }
	// Choreographer: frame callbacks come when the main thread next waits
	jm["android/view/Choreographer.getInstance()Landroid/view/Choreographer;"] = func(c *jcall) uint64 {
		return c.New(&jobj{cls: "android/view/Choreographer"})
	}
	jm["android/view/Choreographer.postFrameCallback(Landroid/view/Choreographer$FrameCallback;)V"] = func(c *jcall) uint64 {
		c.m.frameCallbacks = append(c.m.frameCallbacks, c.Obj(0))
		return 0
	}
	jm["android/view/Choreographer.removeFrameCallback(Landroid/view/Choreographer$FrameCallback;)V"] = func(c *jcall) uint64 { return 0 }
	jm["android/view/Window.setFlags(II)V"] = func(c *jcall) uint64 { return 0 }
	jm["android/view/Window.addFlags(I)V"] = func(c *jcall) uint64 { return 0 }
	jm["android/view/Window.clearFlags(I)V"] = func(c *jcall) uint64 { return 0 }
}

// AndroidVsync is the display's frame signal: the Choreographer's frame
// callbacks waiting for it are called (each once; they post themselves
// again for the next frame).
func (m *Machine) AndroidVsync() {
	cbs := m.frameCallbacks
	m.frameCallbacks = nil
	for _, cb := range cbs {
		t := m.jni.ref(&jobj{cls: "java/lang/Long", val: int64(m.clock() * 1e9)})
		m.callJava(cb, "android/view/Choreographer$FrameCallback", "doFrame", "(J)V", t)
	}
}

// Activity is the app's activity object (UnityPlayerActivity).
func (m *Machine) Activity() uint32 {
	if m.activity == 0 {
		m.activity = m.jni.ref(&jobj{cls: "com/unity3d/player/UnityPlayerActivity"})
	}
	return m.activity
}

func init() {
	act := func(c *jcall) uint64 { return uint64(c.m.Activity()) }
	javaMethods["com/unity3d/player/UnityPlayer.currentActivity(field:Landroid/app/Activity;)"] = act
	javaMethods["com/unity3d/player/UnityPlayer.currentActivity(field:Ljava/lang/Object;)"] = act
}

func init() {
	jm := javaMethods
	rh := "com/unity3d/player/ReflectionHelper"
	clsOf := func(c *jcall, i int) string {
		if o := c.Obj(i); o != nil {
			if s, ok := o.val.(string); ok {
				return strings.ReplaceAll(s, ".", "/")
			}
		}
		return "java/lang/Object"
	}
	// C#'s AndroidJavaObject finds methods and fields through these
	jm[rh+".getMethodID(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/String;Z)Ljava/lang/reflect/Method;"] = func(c *jcall) uint64 {
		return c.New(&jobj{cls: "java/lang/reflect/Method", val: &jmethod{cls: clsOf(c, 0), name: c.Str(1), sig: c.Str(2), static: c.Bool(3)}})
	}
	jm[rh+".getConstructorID(Ljava/lang/Class;Ljava/lang/String;)Ljava/lang/reflect/Constructor;"] = func(c *jcall) uint64 {
		return c.New(&jobj{cls: "java/lang/reflect/Constructor", val: &jmethod{cls: clsOf(c, 0), name: "<init>", sig: c.Str(1)}})
	}
	jm[rh+".getFieldID(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/String;Z)Ljava/lang/reflect/Field;"] = func(c *jcall) uint64 {
		return c.New(&jobj{cls: "java/lang/reflect/Field", val: &jmethod{cls: clsOf(c, 0), name: c.Str(1), sig: "field:" + c.Str(2), static: c.Bool(3)}})
	}
	jm[rh+".newProxyInstance(ILjava/lang/Class;)Ljava/lang/Object;"] = func(c *jcall) uint64 {
		return c.New(&jobj{cls: "com/unity3d/player/Proxy", val: jproxy{ptr: c.args[0], ifaces: []uint32{uint32(c.args[1])}, unity: true}})
	}
	jm[rh+".newProxyInstance(I[Ljava/lang/Class;)Ljava/lang/Object;"] = func(c *jcall) uint64 {
		var ifaces []uint32
		if o := c.Obj(1); o != nil {
			ifaces, _ = o.val.([]uint32)
		}
		return c.New(&jobj{cls: "com/unity3d/player/Proxy", val: jproxy{ptr: c.args[0], ifaces: ifaces, unity: true}})
	}
	jm[rh+".setNativeExceptionOnProxy(Ljava/lang/Object;JZ)V"] = func(c *jcall) uint64 { return 0 }
	jm["java/lang/System.nanoTime()J"] = func(c *jcall) uint64 { return uint64(c.m.clock() * 1e9) }
	jm["java/lang/Class.getName()Ljava/lang/String;"] = func(c *jcall) uint64 {
		s, _ := c.this.val.(string)
		return c.Str2(strings.ReplaceAll(s, "/", "."))
	}
}

func init() {
	forName := func(c *jcall) uint64 {
		return uint64(c.m.jni.class(strings.ReplaceAll(c.Str(0), ".", "/")))
	}
	javaMethods["java/lang/Class.forName(Ljava/lang/String;)Ljava/lang/Object;"] = forName
	javaMethods["java/lang/Class.forName(Ljava/lang/String;)Ljava/lang/Class;"] = forName
}

// motion is a MotionEvent: one finger.
type motion struct {
	action int32 // 0 down, 1 up, 2 move
	x, y   float32
	time   int64 // ms
	stick  bool  // a controller's stick: x and y are its lean, -1 to 1
}

// AndroidTouch passes a touch on the screen (x, y in screen pixels) to the
// app: action 0 down, 1 up, 2 move.
func (m *Machine) AndroidTouch(action int, x, y float32) {
	ev := m.jni.ref(&jobj{cls: "android/view/MotionEvent", val: &motion{action: int32(action), x: x, y: y, time: int64(m.clock() * 1000)}})
	m.CallNative("com/unity3d/player/UnityPlayer.nativeInjectEvent(Landroid/view/InputEvent;)Z", 0, ev)
}

func init() {
	javaSupers["android/view/MotionEvent"] = "android/view/InputEvent"
	jm := javaMethods
	me := "android/view/MotionEvent"
	mo := func(c *jcall) *motion { v, _ := c.this.val.(*motion); return v }
	f32 := func(f float32) uint64 { return uint64(math.Float32bits(f)) }
	for _, k := range []string{me, "android/view/InputEvent"} {
		jm[k+".getSource()I"] = func(c *jcall) uint64 {
			if e := mo(c); e != nil && e.stick {
				return 0x01000010 // joystick
			}
			return 0x1002 // touchscreen
		}
		jm[k+".getDeviceId()I"] = func(c *jcall) uint64 {
			if e := mo(c); e != nil && e.stick {
				return 2 // the controller, as its buttons' (see AndroidKey)
			}
			return 1
		}
		jm[k+".getEventTime()J"] = func(c *jcall) uint64 {
			if e := mo(c); e != nil {
				return uint64(e.time)
			}
			return 0
		}
	}
	jm[me+".getAction()I"] = func(c *jcall) uint64 { return uint64(mo(c).action) }
	jm[me+".getActionMasked()I"] = jm[me+".getAction()I"]
	jm[me+".getActionIndex()I"] = func(c *jcall) uint64 { return 0 }
	jm[me+".getPointerCount()I"] = func(c *jcall) uint64 { return 1 }
	jm[me+".getPointerId(I)I"] = func(c *jcall) uint64 { return 0 }
	jm[me+".getToolType(I)I"] = func(c *jcall) uint64 { return 1 } // finger
	jm[me+".getButtonState()I"] = func(c *jcall) uint64 { return 0 }
	jm[me+".getHistorySize()I"] = func(c *jcall) uint64 { return 0 }
	jm[me+".getX(I)F"] = func(c *jcall) uint64 { return f32(mo(c).x) }
	jm[me+".getY(I)F"] = func(c *jcall) uint64 { return f32(mo(c).y) }
	jm[me+".getX()F"] = jm[me+".getX(I)F"]
	jm[me+".getY()F"] = jm[me+".getY(I)F"]
	jm[me+".getRawX()F"] = jm[me+".getX(I)F"]
	jm[me+".getRawY()F"] = jm[me+".getY(I)F"]
	jm[me+".getPressure(I)F"] = func(c *jcall) uint64 { return f32(1) }
	jm[me+".getSize(I)F"] = func(c *jcall) uint64 { return f32(0.1) }
	jm[me+".getAxisValue(II)F"] = func(c *jcall) uint64 {
		switch c.Int(0) {
		case 0:
			return f32(mo(c).x)
		case 1:
			return f32(mo(c).y)
		}
		return 0
	}
	jm[me+".getAxisValue(I)F"] = jm[me+".getAxisValue(II)F"]
	jm[me+".obtain(Landroid/view/MotionEvent;)Landroid/view/MotionEvent;"] = func(c *jcall) uint64 {
		if o := c.Obj(0); o != nil {
			cp := *o.val.(*motion)
			return c.New(&jobj{cls: me, val: &cp})
		}
		return 0
	}
	jm[me+".recycle()V"] = func(c *jcall) uint64 { return 0 }
}

// The Smart Cycle's bike, as the games' Java bridge to it
// (com.fisherprice.smartcycle.unitybridge.UnityBridge) answers.
func init() {
	jm := javaMethods
	ub := "com/fisherprice/smartcycle/unitybridge/UnityBridge"
	single := func(c *jcall) uint64 {
		k := "single:" + ub
		if h, ok := c.m.jni.idIdx[k]; ok {
			return uint64(h)
		}
		h := c.m.jni.ref(&jobj{cls: ub})
		c.m.jni.idIdx[k] = h
		return uint64(h)
	}
	jm[ub+".instance()L"+ub+";"] = single
	jm[ub+".anyPeripheralsConnected()Z"] = func(c *jcall) uint64 { return 1 }
	jm[ub+".checkBluetoothAndPermissions()I"] = func(c *jcall) uint64 { return 0 }
	jm[ub+".getDeviceInt()I"] = func(c *jcall) uint64 { return 1 }
	jm[ub+".getFirmwareVersion()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("8") }
	jm[ub+".getBatteryLevel()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("HIGH") }
	jm[ub+".getLanguage()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("en") }
	jm[ub+".getCountry()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("US") }
	jm["java/lang/String.<init>(Ljava/lang/String;)V"] = func(c *jcall) uint64 { c.this.val = c.Str(0); return 0 }
	javaStatics["android/content/pm/PackageManager.FEATURE_TOUCHSCREEN"] = "android.hardware.touchscreen"
	javaStatics["android/content/pm/PackageManager.PERMISSION_GRANTED"] = int32(0)
	javaStatics["android/content/pm/PackageManager.GET_META_DATA"] = int32(128)
	javaStatics["android/content/Context.DISPLAY_SERVICE"] = "display"
	javaStatics["android/content/Context.MEDIA_ROUTER_SERVICE"] = "media_router"
	javaStatics["android/content/pm/PackageManager.FEATURE_AUDIO_LOW_LATENCY"] = "android.hardware.audio.low_latency"
}

func init() {
	// android.net.Uri's encode keeps letters, digits and _-!.~'()*
	keep := func(b byte) bool {
		return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.IndexByte("_-!.~'()*", b) >= 0
	}
	javaMethods["android/net/Uri.encode(Ljava/lang/String;)Ljava/lang/String;"] = func(c *jcall) uint64 {
		s := c.Str(0)
		var b strings.Builder
		for i := 0; i < len(s); i++ {
			if keep(s[i]) {
				b.WriteByte(s[i])
			} else {
				b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(s[i])+0x100, 16)[1:]))
			}
		}
		return c.Str2(b.String())
	}
	javaMethods["android/net/Uri.decode(Ljava/lang/String;)Ljava/lang/String;"] = func(c *jcall) uint64 {
		s, err := url.PathUnescape(strings.ReplaceAll(c.Str(0), "+", "%2B"))
		if err != nil {
			s = c.Str(0)
		}
		return c.Str2(s)
	}
}

func init() {
	jm := javaMethods
	jm["android/media/AudioTrack.getNativeOutputSampleRate(I)I"] = func(c *jcall) uint64 { return 48000 }
	jm["android/media/AudioTrack.getMinBufferSize(III)I"] = func(c *jcall) uint64 { return 3840 }
	jm["android/media/AudioManager.getProperty(Ljava/lang/String;)Ljava/lang/String;"] = func(c *jcall) uint64 {
		switch c.Str(0) {
		case "android.media.property.OUTPUT_SAMPLE_RATE":
			return c.Str2("48000")
		case "android.media.property.OUTPUT_FRAMES_PER_BUFFER":
			return c.Str2("240")
		}
		return 0
	}
	jm["android/media/AudioManager.getStreamVolume(I)I"] = func(c *jcall) uint64 { return 10 }
	jm["android/media/AudioManager.getStreamMaxVolume(I)I"] = func(c *jcall) uint64 { return 15 }
	jm["android/media/AudioManager.getRingerMode()I"] = func(c *jcall) uint64 { return 2 }
	jm["android/media/AudioManager.requestAudioFocus(Landroid/media/AudioManager$OnAudioFocusChangeListener;II)I"] = func(c *jcall) uint64 { return 1 }
	javaSupers["android/app/NativeActivity"] = "android/app/Activity"
}

// keyPress is a KeyEvent: a key or a game controller's button.
type keyPress struct {
	action int32 // 0 down, 1 up
	code   int32 // KEYCODE_*
	source int32
	time   int64 // ms
}

// arrowShortcuts are the apps whose makers left test shortcuts on the arrow
// keys, which a D-pad presses too: in Hot Wheels right starts a race
// wherever the car is (in the middle of the sums it never ends), in Blaze
// up is a free boost. A stick moves through their screens as well and
// presses no arrow key.
var arrowShortcuts = map[string]bool{
	"com.fisherprice.smartcyclehotwheelsGoogle":    true,
	"com.fisherprice.smartcycleblazeGoogle":        true,
	"com.fisherprice.smartcycleblazeandthemonster": true,
}

// leanStick leans a controller's left stick the way of a D-pad button
// (KEYCODE_DPAD_UP, DOWN, LEFT, RIGHT: 19 to 22), or lets it go.
func (m *Machine) leanStick(code int, down bool) {
	i := code - 19
	m.dpadHeld[i] = down
	v := func(neg, pos int) (f float32) {
		if m.dpadHeld[neg] {
			f--
		}
		if m.dpadHeld[pos] {
			f++
		}
		return f
	}
	ev := m.jni.ref(&jobj{cls: "android/view/MotionEvent", val: &motion{action: 2, x: v(2, 3), y: v(0, 1), stick: true, time: int64(m.clock() * 1000)}})
	m.CallNative("com/unity3d/player/UnityPlayer.nativeInjectEvent(Landroid/view/InputEvent;)Z", 0, ev)
	// the screens show what is chosen only once a key was pressed: the
	// stick's own button, which the games have no use for, goes with it
	m.AndroidKey(106, down, true) // KEYCODE_BUTTON_THUMBL
}

// AndroidKey passes a key or controller button (an Android KEYCODE_*) to
// the app, as a game controller's when pad is set.
func (m *Machine) AndroidKey(code int, down, pad bool) {
	if code >= 19 && code <= 22 && m.Android != nil && arrowShortcuts[m.Android.Package] {
		m.leanStick(code, down)
		return
	}
	k := &keyPress{code: int32(code), time: int64(m.clock() * 1000), source: 0x101} // keyboard
	if code >= 19 && code <= 23 {
		k.source = 0x201 // the D-pad (a TV remote's)
	}
	if pad {
		k.source = 0x401 // gamepad
	}
	if !down {
		k.action = 1
	}
	ev := m.jni.ref(&jobj{cls: "android/view/KeyEvent", val: k})
	m.CallNative("com/unity3d/player/UnityPlayer.nativeInjectEvent(Landroid/view/InputEvent;)Z", 0, ev)
}

func init() {
	javaSupers["android/view/KeyEvent"] = "android/view/InputEvent"
	jm := javaMethods
	ke := "android/view/KeyEvent"
	kp := func(c *jcall) *keyPress { v, _ := c.this.val.(*keyPress); return v }
	get := func(f func(k *keyPress) uint64) func(c *jcall) uint64 {
		return func(c *jcall) uint64 {
			if k := kp(c); k != nil {
				return f(k)
			}
			return 0
		}
	}
	jm[ke+".getKeyCode()I"] = get(func(k *keyPress) uint64 { return uint64(k.code) })
	jm[ke+".getAction()I"] = get(func(k *keyPress) uint64 { return uint64(k.action) })
	jm[ke+".getSource()I"] = get(func(k *keyPress) uint64 { return uint64(k.source) })
	jm[ke+".getDeviceId()I"] = get(func(k *keyPress) uint64 { return 2 })
	jm[ke+".getEventTime()J"] = get(func(k *keyPress) uint64 { return uint64(k.time) })
	jm[ke+".getDownTime()J"] = jm[ke+".getEventTime()J"]
	jm[ke+".getRepeatCount()I"] = func(c *jcall) uint64 { return 0 }
	jm[ke+".getMetaState()I"] = func(c *jcall) uint64 { return 0 }
	jm[ke+".getFlags()I"] = func(c *jcall) uint64 { return 0 }
	jm[ke+".getScanCode()I"] = func(c *jcall) uint64 { return 0 }
	jm[ke+".getUnicodeChar()I"] = func(c *jcall) uint64 { return 0 }
	jm[ke+".getUnicodeChar(I)I"] = func(c *jcall) uint64 { return 0 }
	jm[ke+".isSystem()Z"] = func(c *jcall) uint64 { return 0 }
	jm[ke+".getCharacters()Ljava/lang/String;"] = func(c *jcall) uint64 { return 0 }
}

// The input devices Android lists: one game controller (device 2), so a
// game sees a controller's buttons and sticks.
func init() {
	jm := javaMethods
	id := "android/view/InputDevice"
	jm[id+".getDeviceIds()[I"] = func(c *jcall) uint64 {
		return c.New(&jobj{cls: "[I", val: jarray{[]byte{2, 0, 0, 0}, 4}})
	}
	jm[id+".getDevice(I)Landroid/view/InputDevice;"] = func(c *jcall) uint64 {
		if c.Int(0) != 2 {
			return 0
		}
		return c.New(&jobj{cls: id})
	}
	jm[id+".getId()I"] = func(c *jcall) uint64 { return 2 }
	jm[id+".getName()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("Hopper Controller") }
	jm[id+".getDescriptor()Ljava/lang/String;"] = func(c *jcall) uint64 { return c.Str2("hopper-controller-1") }
	jm[id+".getSources()I"] = func(c *jcall) uint64 { return 0x401 | 0x1000010 } // gamepad, joystick
	jm[id+".getVendorId()I"] = func(c *jcall) uint64 { return 0x045e }
	jm[id+".getProductId()I"] = func(c *jcall) uint64 { return 0x02e0 }
	jm[id+".isVirtual()Z"] = func(c *jcall) uint64 { return 0 }
	jm[id+".isExternal()Z"] = func(c *jcall) uint64 { return 1 }
	jm[id+".getKeyboardType()I"] = func(c *jcall) uint64 { return 1 } // non-alphabetic
	jm[id+".supportsSource(I)Z"] = func(c *jcall) uint64 { return b2u64(c.Int(0)&(0x401|0x1000010) == c.Int(0)) }
	// the sticks (X, Y, Z, RZ), the D-pad hat (HAT_X, HAT_Y) and the
	// triggers (LTRIGGER, RTRIGGER)
	mr := "android/view/InputDevice$MotionRange"
	axes := []int32{0, 1, 11, 14, 15, 16, 17, 18}
	rng := func(c *jcall, axis int32) uint64 {
		for _, a := range axes {
			if a == axis {
				return c.New(&jobj{cls: mr, val: axis})
			}
		}
		return 0
	}
	jm[id+".getMotionRange(I)Landroid/view/InputDevice$MotionRange;"] = func(c *jcall) uint64 { return rng(c, c.Int(0)) }
	jm[id+".getMotionRange(II)Landroid/view/InputDevice$MotionRange;"] = func(c *jcall) uint64 { return rng(c, c.Int(0)) }
	jm[id+".getMotionRanges()Ljava/util/List;"] = func(c *jcall) uint64 {
		var l []uint32
		for _, a := range axes {
			l = append(l, c.m.jni.ref(&jobj{cls: mr, val: a}))
		}
		return c.New(&jobj{cls: "java/util/ArrayList", val: l})
	}
	ax := func(c *jcall) int32 { v, _ := c.this.val.(int32); return v }
	f32 := func(f float32) uint64 { return uint64(math.Float32bits(f)) }
	jm[mr+".getAxis()I"] = func(c *jcall) uint64 { return uint64(ax(c)) }
	jm[mr+".getSource()I"] = func(c *jcall) uint64 { return 0x1000010 }
	jm[mr+".getMin()F"] = func(c *jcall) uint64 {
		if a := ax(c); a == 17 || a == 18 {
			return f32(0)
		}
		return f32(-1)
	}
	jm[mr+".getMax()F"] = func(c *jcall) uint64 { return f32(1) }
	jm[mr+".getRange()F"] = func(c *jcall) uint64 {
		if a := ax(c); a == 17 || a == 18 {
			return f32(1)
		}
		return f32(2)
	}
	jm[mr+".getFlat()F"] = func(c *jcall) uint64 { return f32(0.05) }
	jm[mr+".getFuzz()F"] = func(c *jcall) uint64 { return f32(0) }
	jm[mr+".getResolution()F"] = func(c *jcall) uint64 { return f32(0) }
}

func b2u64(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

func init() {
	kc := "android/view/KeyCharacterMap"
	javaMethods[kc+".load(I)Landroid/view/KeyCharacterMap;"] = func(c *jcall) uint64 { return c.New(&jobj{cls: kc}) }
	javaMethods[kc+".get(II)I"] = func(c *jcall) uint64 { return 0 } // no character for a controller's buttons
	javaMethods[kc+".getKeyboardType()I"] = func(c *jcall) uint64 { return 1 }
}

// java.util.List: an ArrayList of object handles ([]uint32).
func init() {
	jm := javaMethods
	list := func(c *jcall) []uint32 { v, _ := c.this.val.([]uint32); return v }
	for _, k := range []string{"java/util/List", "java/util/ArrayList", "java/util/Collection"} {
		jm[k+".size()I"] = func(c *jcall) uint64 { return uint64(len(list(c))) }
		jm[k+".isEmpty()Z"] = func(c *jcall) uint64 { return b2u64(len(list(c)) == 0) }
		jm[k+".get(I)Ljava/lang/Object;"] = func(c *jcall) uint64 {
			l := list(c)
			if i := int(c.Int(0)); i >= 0 && i < len(l) {
				return uint64(l[i])
			}
			return 0
		}
	}
	javaSupers["java/util/ArrayList"] = "java/util/List"
}

type jiter struct {
	items []uint32
	i     int
}

func init() {
	jm := javaMethods
	for _, k := range []string{"java/util/List", "java/util/ArrayList", "java/util/Collection"} {
		jm[k+".iterator()Ljava/util/Iterator;"] = func(c *jcall) uint64 {
			l, _ := c.this.val.([]uint32)
			return c.New(&jobj{cls: "java/util/Iterator", val: &jiter{items: l}})
		}
	}
	it := func(c *jcall) *jiter { v, _ := c.this.val.(*jiter); return v }
	jm["java/util/Iterator.hasNext()Z"] = func(c *jcall) uint64 {
		v := it(c)
		return b2u64(v != nil && v.i < len(v.items))
	}
	jm["java/util/Iterator.next()Ljava/lang/Object;"] = func(c *jcall) uint64 {
		v := it(c)
		if v == nil || v.i >= len(v.items) {
			return 0
		}
		v.i++
		return uint64(v.items[v.i-1])
	}
}
