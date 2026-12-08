package ios

import (
	"encoding/json"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// The Java classes Android apps' native code reaches through JNI, as far
// as Unity's player needs them: the activity (a Context), files and
// folders, the display, preferences, Build and Locale.

// The emulated tablet's screen (landscape), like a 7-inch tablet of 2015.
const (
	androidW   = 1280
	androidH   = 800
	androidDPI = 213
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
			c.m.Log("android: dialog %s: %s", n[3:], c.Str(0))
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
	jm["java/lang/Runtime.availableProcessors()I"] = func(c *jcall) uint64 { return 2 }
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
		return uint64(b2u(strings.Contains(c.Str(0), "touchscreen") || strings.Contains(c.Str(0), "bluetooth")))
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
