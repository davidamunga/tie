package gradle

import (
	"reflect"
	"testing"

	"github.com/davidamunga/tie/internal/config"
)

func TestStripCommentsKeepsLinesAndStrings(t *testing.T) {
	src := "a // x\n/* one\ntwo */ b \"http://x\" 'c//d'\n"
	got := StripComments(src)
	want := "a \n\n b \"http://x\" 'c//d'\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestBlockAndBuildTypes(t *testing.T) {
	src := `android {
    buildTypes {
        debug { applicationIdSuffix = ".debug" }
        create("internal") {
            initWith(getByName("release"))
            applicationIdSuffix = ".internal"
        }
        release { isMinifyEnabled = true }
        all { }
    }
}`
	body, ok := Block(src, "buildTypes")
	if !ok {
		t.Fatal("no buildTypes block")
	}
	want := map[string]config.Build{"debug": {IDSuffix: ".debug"}, "internal": {IDSuffix: ".internal"}, "release": {}}
	if got := BuildTypes(body); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestAssignments(t *testing.T) {
	src := StripComments(`android {
    defaultConfig {
        versionCode = 7
        versionName = "1.2.0" // the store version
        // versionCode = 1
    }
    productFlavors { free { versionCode 8 } }
}
android.defaultConfig.setVersionCode(9)
val v = libs.versions.versionCode.get()
versionCode = tieVersion.getProperty("versionCode").toInt()
`)
	got := Assignments(src, "versionCode")
	want := []Assignment{
		{3, "7"},
		{7, "8"},
		{9, "9"},
		{11, `tieVersion.getProperty("versionCode").toInt()`},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if got := Assignments(src, "versionName"); len(got) != 1 || got[0].Expr != `"1.2.0"` || got[0].Line != 4 {
		t.Errorf("versionName: %+v", got)
	}
}
