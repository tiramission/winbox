package contextmenu

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

const sampleManifest = `<?xml version="1.0" encoding="utf-8"?>
<Package xmlns="http://schemas.microsoft.com/appx/manifest/foundation/windows10"
	xmlns:uap="http://schemas.microsoft.com/appx/manifest/uap/windows10"
	xmlns:desktop4="http://schemas.microsoft.com/appx/manifest/desktop/windows10/4"
	xmlns:desktop5="http://schemas.microsoft.com/appx/manifest/desktop/windows10/5">
	<Identity Name="Sample.Package" Publisher="CN=Sample" Version="1.2.3.0" ProcessorArchitecture="x64" />
	<Properties>
		<DisplayName>ms-resource:AppName</DisplayName>
		<PublisherDisplayName>Sample Publisher</PublisherDisplayName>
		<Logo>Assets\StoreLogo.png</Logo>
	</Properties>
	<Applications>
		<Application Id="SampleApp">
			<uap:VisualElements DisplayName="Sample" Square150x150Logo="Assets\Tile.png" Square44x44Logo="Assets\AppList.png" />
			<Extensions>
				<desktop4:Extension Category="windows.fileExplorerContextMenus">
					<desktop4:FileExplorerContextMenus>
						<desktop5:ItemType Type="*">
							<desktop5:Verb Id="OpenWithSample" Clsid="11111111-1111-1111-1111-111111111111" />
						</desktop5:ItemType>
						<desktop5:ItemType Type="Directory">
							<desktop5:Verb Id="OpenWithSample" Clsid="11111111-1111-1111-1111-111111111111" />
						</desktop5:ItemType>
						<desktop5:ItemType Type="Directory\Background">
							<desktop5:Verb Id="SampleBackground" Clsid="22222222-2222-2222-2222-222222222222" />
						</desktop5:ItemType>
					</desktop4:FileExplorerContextMenus>
				</desktop4:Extension>
			</Extensions>
		</Application>
	</Applications>
</Package>`

func TestParseManifestGroupsContextMenuCommands(t *testing.T) {
	info, ok := parseManifest([]byte(sampleManifest))
	if !ok {
		t.Fatal("manifest with context menus was rejected")
	}
	if info.identityName != "Sample.Package" || info.version != "1.2.3.0" || info.architecture != "x64" {
		t.Fatalf("identity not parsed: %+v", info)
	}
	if info.publisherDisplayName != "Sample Publisher" || info.appID != "SampleApp" || info.logo != "Assets\\AppList.png" {
		t.Fatalf("properties not parsed: %+v", info)
	}
	if len(info.items) != 2 {
		t.Fatalf("items = %+v, want 2 grouped commands", info.items)
	}
	if info.items[0].Verb != "OpenWithSample" || info.items[0].CLSID != "11111111-1111-1111-1111-111111111111" ||
		len(info.items[0].Types) != 2 || info.items[0].Types[0] != "*" || info.items[0].Types[1] != "Directory" {
		t.Fatalf("first command not grouped by verb and class: %+v", info.items[0])
	}
	if info.items[1].Verb != "SampleBackground" || len(info.items[1].Types) != 1 || info.items[1].Types[0] != "Directory\\Background" {
		t.Fatalf("second command = %+v", info.items[1])
	}
}

func TestParseManifestSkipsPackagesWithoutContextMenus(t *testing.T) {
	without := "<Package><Identity Name=\"Plain\" /><Properties><DisplayName>Plain</DisplayName></Properties></Package>"
	if _, ok := parseManifest([]byte(without)); ok {
		t.Fatal("package without context menus was accepted")
	}
	if _, ok := parseManifest([]byte("<Package>")); ok {
		t.Fatal("malformed manifest was accepted")
	}
}

func TestFindManifestInsideSparseMSIXAndLoadLogo(t *testing.T) {
	root := t.TempDir()
	archivePath := filepath.Join(root, "shell.x64.msix")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	writeEntry := func(name string, data []byte) {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	writeEntry("AppxManifest.xml", []byte(sampleManifest))
	writeEntry("Assets/AppList.scale-200.png", pngBytes(t, 88, color.RGBA{R: 10, G: 20, B: 30, A: 255}))
	writeEntry("Assets/AppList.targetsize-48.png", pngBytes(t, 48, color.RGBA{R: 40, G: 120, B: 220, A: 255}))
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	manifest, ok := findManifest(root)
	if !ok {
		t.Fatal("sparse package manifest in msix was not found")
	}
	if manifest.archive != archivePath || manifest.prefix != "" {
		t.Fatalf("manifest source = %+v", manifest)
	}
	info, ok := parseManifest(manifest.content)
	if !ok || len(info.items) != 2 {
		t.Fatalf("msix manifest was not parsed: %+v", info)
	}
	icon := loadLogo(root, manifest, info.logo)
	if icon == nil || icon.Bounds().Dx() != 48 || icon.Bounds().Dy() != 48 {
		t.Fatalf("icon = %v, want the 48px asset from the msix", icon)
	}
}

func TestChooseAssetPrefersBalancedIcon(t *testing.T) {
	names := []string{
		"AppList.scale-200.png",
		"AppList.altform-lightunplated_targetsize-48.png",
		"AppList.targetsize-48_contrast-black.png",
		"AppList.targetsize-32.png",
		"AppList.targetsize-48.png",
		"AppList.text",
	}
	if got := chooseAsset(names, "AppList.png"); got != "AppList.targetsize-48.png" {
		t.Fatalf("chose %q, want the 48px color asset", got)
	}
	if got := chooseAsset([]string{"AppList.scale-200.png", "AppList.scale-100.png"}, "AppList.png"); got != "AppList.scale-100.png" {
		t.Fatalf("chose %q, want the 100%% scale asset", got)
	}
	if got := chooseAsset([]string{"Other.png"}, "AppList.png"); got != "" {
		t.Fatalf("unrelated asset was chosen: %q", got)
	}
}

func TestPackageFamilyUsesPublisherID(t *testing.T) {
	got := packageFamily("Sample.Package_1.2.3.0_x64__abcdef", "Sample.Package")
	if got != "Sample.Package_abcdef" {
		t.Fatalf("family = %q", got)
	}
}

func pngBytes(t *testing.T, size int, fill color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetRGBA(x, y, fill)
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
