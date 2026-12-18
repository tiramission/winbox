// Package contextmenu reads the packaged apps that add commands to the
// Windows 11 File Explorer context menu.
package contextmenu

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/tiramission/winbox/source/internal/winapi"
)

const (
	repositoryPackages = "Software\\Classes\\Local Settings\\Software\\Microsoft\\Windows\\CurrentVersion\\AppModel\\Repository\\Packages"
	contextMenuMarker  = "FileExplorerContextMenus"
)

// MenuItem is one command a package adds, grouped by its verb and COM class.
type MenuItem struct {
	Verb  string
	CLSID string
	Types []string
}

// Package is an installed AppX or MSIX package that registers at least one
// Windows 11 context menu command.
type Package struct {
	Name            string
	PackageID       string
	FamilyName      string
	Version         string
	Architecture    string
	Publisher       string
	InstallLocation string
	Icon            image.Image
	Items           []MenuItem
}

// Scan lists packages registered for the current user that declare
// FileExplorerContextMenus in their package manifest.
func Scan() ([]Package, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, repositoryPackages, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return nil, err
	}
	names, err := key.ReadSubKeyNames(-1)
	key.Close()
	if err != nil {
		return nil, err
	}
	packages := make([]Package, 0)
	for _, name := range names {
		if pkg, ok := readPackage(name); ok {
			packages = append(packages, pkg)
		}
	}
	sort.SliceStable(packages, func(i, j int) bool {
		left, right := strings.ToLower(packages[i].Name), strings.ToLower(packages[j].Name)
		if left != right {
			return left < right
		}
		return packages[i].PackageID < packages[j].PackageID
	})
	return packages, nil
}

func readPackage(packageID string) (Package, bool) {
	key, err := registry.OpenKey(registry.CURRENT_USER, repositoryPackages+"\\"+packageID, registry.QUERY_VALUE)
	if err != nil {
		return Package{}, false
	}
	location, _, _ := key.GetStringValue("PackageRootFolder")
	displayName, _, _ := key.GetStringValue("DisplayName")
	key.Close()
	location = strings.TrimSpace(location)
	if location == "" {
		return Package{}, false
	}
	manifest, ok := findManifest(location)
	if !ok || !bytes.Contains(manifest.content, []byte(contextMenuMarker)) {
		return Package{}, false
	}
	info, ok := parseManifest(manifest.content)
	if !ok {
		return Package{}, false
	}
	publisher := strings.TrimSpace(info.publisherDisplayName)
	if publisher == "" {
		publisher = strings.TrimSpace(info.publisher)
	}
	pkg := Package{
		Name:            resolveName(packageID, packageFamily(packageID, info.identityName), info.appID, displayName, info.displayName, info.identityName),
		PackageID:       packageID,
		FamilyName:      packageFamily(packageID, info.identityName),
		Version:         info.version,
		Architecture:    info.architecture,
		Publisher:       publisher,
		InstallLocation: location,
		Items:           info.items,
	}
	if info.logo != "" {
		pkg.Icon = loadLogo(location, manifest, info.logo)
	}
	return pkg, true
}

func packageFamily(packageID, identityName string) string {
	parts := strings.Split(packageID, "_")
	if len(parts) >= 5 && parts[0] != "" && parts[len(parts)-1] != "" {
		return parts[0] + "_" + parts[len(parts)-1]
	}
	if len(parts) >= 2 && parts[0] != "" && parts[len(parts)-1] != "" {
		return parts[0] + "_" + parts[len(parts)-1]
	}
	if identityName != "" {
		return identityName
	}
	return packageID
}

type manifestInfo struct {
	identityName, publisher, version, architecture string
	displayName, publisherDisplayName, logo        string
	appID                                          string
	items                                          []MenuItem
}

type manifestSource struct {
	content []byte
	archive string
	prefix  string
}

func findManifest(root string) (manifestSource, bool) {
	loose := filepath.Join(root, "AppxManifest.xml")
	if content, err := os.ReadFile(loose); err == nil {
		return manifestSource{content: content}, true
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return manifestSource{}, false
	}
	var fallback *manifestSource
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		extension := strings.ToLower(filepath.Ext(entry.Name()))
		if extension != ".msix" && extension != ".appx" {
			continue
		}
		archive := filepath.Join(root, entry.Name())
		content, prefix, err := readArchiveManifest(archive)
		if err != nil {
			continue
		}
		source := manifestSource{content: content, archive: archive, prefix: prefix}
		if bytes.Contains(content, []byte(contextMenuMarker)) {
			return source, true
		}
		if fallback == nil {
			fallback = &source
		}
	}
	if fallback != nil {
		return *fallback, true
	}
	return manifestSource{}, false
}

func readArchiveManifest(archive string) ([]byte, string, error) {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return nil, "", err
	}
	defer reader.Close()
	var manifest *zip.File
	for _, file := range reader.File {
		if !strings.EqualFold(path.Base(file.Name), "AppxManifest.xml") {
			continue
		}
		if manifest == nil || len(file.Name) < len(manifest.Name) {
			manifest = file
		}
	}
	if manifest == nil {
		return nil, "", os.ErrNotExist
	}
	stream, err := manifest.Open()
	if err != nil {
		return nil, "", err
	}
	defer stream.Close()
	content, err := io.ReadAll(io.LimitReader(stream, 8<<20))
	if err != nil {
		return nil, "", err
	}
	prefix := path.Dir(manifest.Name)
	if prefix == "." || prefix == "/" {
		prefix = ""
	}
	return content, prefix, nil
}

type xmlNode struct {
	name     xml.Name
	attrs    map[string]string
	text     string
	children []*xmlNode
}

func (node *xmlNode) attr(name string) string {
	if node == nil {
		return ""
	}
	return strings.TrimSpace(node.attrs[name])
}

func (node *xmlNode) child(name string) *xmlNode {
	if node == nil {
		return nil
	}
	for _, candidate := range node.children {
		if candidate.name.Local == name {
			return candidate
		}
	}
	return nil
}

func (node *xmlNode) childText(name string) string {
	if child := node.child(name); child != nil {
		return strings.TrimSpace(child.text)
	}
	return ""
}

func parseXML(content []byte) (*xmlNode, error) {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	var root *xmlNode
	var stack []*xmlNode
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch value := token.(type) {
		case xml.StartElement:
			node := &xmlNode{name: value.Name, attrs: make(map[string]string, len(value.Attr))}
			for _, attr := range value.Attr {
				node.attrs[attr.Name.Local] = attr.Value
			}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, node)
			} else {
				root = node
			}
			stack = append(stack, node)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(value)
			}
		}
	}
	return root, nil
}

func parseManifest(content []byte) (manifestInfo, bool) {
	root, err := parseXML(content)
	if err != nil || root == nil {
		return manifestInfo{}, false
	}
	var info manifestInfo
	if identity := root.child("Identity"); identity != nil {
		info.identityName = identity.attr("Name")
		info.publisher = identity.attr("Publisher")
		info.version = identity.attr("Version")
		info.architecture = identity.attr("ProcessorArchitecture")
	}
	if properties := root.child("Properties"); properties != nil {
		info.displayName = properties.childText("DisplayName")
		info.publisherDisplayName = properties.childText("PublisherDisplayName")
		info.logo = properties.childText("Logo")
	}
	var items []MenuItem
	index := map[string]int{}
	for _, applications := range root.children {
		if applications.name.Local != "Applications" {
			continue
		}
		for _, app := range applications.children {
			if app.name.Local != "Application" {
				continue
			}
			menus := collectMenus(app)
			if len(menus) == 0 {
				continue
			}
			if info.appID == "" {
				info.appID = app.attr("Id")
				if visual := firstDescendant(app, "VisualElements", func(node *xmlNode) bool {
					return node.attr("Square44x44Logo") != "" || node.attr("Logo") != ""
				}); visual != nil {
					logo := visual.attr("Square44x44Logo")
					if logo == "" {
						logo = visual.attr("Logo")
					}
					info.logo = logo
				}
			}
			mergeMenus(&items, index, menus)
		}
	}
	if len(items) == 0 {
		mergeMenus(&items, index, collectMenus(root))
	}
	if len(items) == 0 {
		return manifestInfo{}, false
	}
	info.items = items
	return info, true
}

func firstDescendant(node *xmlNode, local string, match func(*xmlNode) bool) *xmlNode {
	if node == nil {
		return nil
	}
	for _, child := range node.children {
		if child.name.Local == local && match(child) {
			return child
		}
		if found := firstDescendant(child, local, match); found != nil {
			return found
		}
	}
	return nil
}

func collectMenus(root *xmlNode) []MenuItem {
	var items []MenuItem
	index := map[string]int{}
	var walk func(*xmlNode)
	walk = func(node *xmlNode) {
		if node == nil {
			return
		}
		if node.name.Local == "FileExplorerContextMenus" {
			mergeMenus(&items, index, menuItems(node))
			return
		}
		for _, child := range node.children {
			walk(child)
		}
	}
	walk(root)
	return items
}

func menuItems(menus *xmlNode) []MenuItem {
	var items []MenuItem
	index := map[string]int{}
	for _, itemType := range menus.children {
		if itemType.name.Local != "ItemType" {
			continue
		}
		kind := itemType.attr("Type")
		if kind == "" {
			continue
		}
		var walkVerbs func(*xmlNode)
		walkVerbs = func(node *xmlNode) {
			if node.name.Local == "Verb" {
				verb := node.attr("Id")
				clsid := node.attr("Clsid")
				if verb == "" && clsid == "" {
					return
				}
				key := strings.ToLower(verb + "|" + clsid)
				i, ok := index[key]
				if !ok {
					i = len(items)
					index[key] = i
					items = append(items, MenuItem{Verb: verb, CLSID: clsid})
				}
				if !containsFold(items[i].Types, kind) {
					items[i].Types = append(items[i].Types, kind)
				}
				return
			}
			for _, child := range node.children {
				walkVerbs(child)
			}
		}
		walkVerbs(itemType)
	}
	return items
}

func mergeMenus(target *[]MenuItem, index map[string]int, add []MenuItem) {
	for _, item := range add {
		key := strings.ToLower(item.Verb + "|" + item.CLSID)
		if i, ok := index[key]; ok {
			for _, kind := range item.Types {
				if !containsFold((*target)[i].Types, kind) {
					(*target)[i].Types = append((*target)[i].Types, kind)
				}
			}
			continue
		}
		index[key] = len(*target)
		*target = append(*target, item)
	}
}

func containsFold(values []string, wanted string) bool {
	for _, value := range values {
		if strings.EqualFold(value, wanted) {
			return true
		}
	}
	return false
}

func resolveName(packageID, familyName, appID, registryName, manifestName, identityName string) string {
	if literalName(registryName) {
		return strings.TrimSpace(registryName)
	}
	if strings.HasPrefix(strings.TrimSpace(registryName), "@{") {
		if resolved := winapi.IndirectString(registryName); literalName(resolved) {
			return resolved
		}
	}
	if resolved := resolveApplicationName(packageID, appID); literalName(resolved) {
		return resolved
	}
	if familyName != "" && appID != "" {
		if resolved := winapi.ShellAppsDisplayName(familyName + "!" + appID); literalName(resolved) {
			return resolved
		}
	}
	if literalName(manifestName) {
		return strings.TrimSpace(manifestName)
	}
	if identityName != "" {
		return identityName
	}
	if base, _, found := strings.Cut(packageID, "_"); found && base != "" {
		return base
	}
	return packageID
}

func literalName(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	return !strings.HasPrefix(strings.ToLower(value), "ms-resource:") && !strings.HasPrefix(value, "@{")
}

func resolveApplicationName(packageID, appID string) string {
	base := repositoryPackages + "\\" + packageID
	if appID != "" {
		if resolved := resolveCapabilityName(base + "\\" + appID + "\\Capabilities"); resolved != "" {
			return resolved
		}
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, base, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return ""
	}
	names, err := key.ReadSubKeyNames(-1)
	key.Close()
	if err != nil {
		return ""
	}
	for _, name := range names {
		if strings.EqualFold(name, appID) {
			continue
		}
		if resolved := resolveCapabilityName(base + "\\" + name + "\\Capabilities"); resolved != "" {
			return resolved
		}
	}
	return ""
}

func resolveCapabilityName(keyPath string) string {
	key, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	value, _, err := key.GetStringValue("ApplicationName")
	key.Close()
	if err != nil {
		return ""
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if strings.HasPrefix(value, "@{") {
		value = winapi.IndirectString(value)
	}
	if literalName(value) {
		return value
	}
	return ""
}

func loadLogo(root string, manifest manifestSource, logo string) image.Image {
	relative := strings.TrimPrefix(strings.ReplaceAll(strings.TrimSpace(logo), "\\", "/"), "/")
	if relative == "" {
		return nil
	}
	if manifest.archive != "" {
		return archiveImage(manifest.archive, manifest.prefix, relative)
	}
	return diskImage(root, relative)
}

func diskImage(root, relative string) image.Image {
	direct := filepath.Join(root, filepath.FromSlash(relative))
	if content, err := os.ReadFile(direct); err == nil {
		return decodeImage(content)
	}
	directory := filepath.Dir(direct)
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	chosen := chooseAsset(names, path.Base(relative))
	if chosen == "" {
		return nil
	}
	content, err := os.ReadFile(filepath.Join(directory, chosen))
	if err != nil {
		return nil
	}
	return decodeImage(content)
}

func archiveImage(archive, prefix, relative string) image.Image {
	reader, err := zip.OpenReader(archive)
	if err != nil {
		return nil
	}
	defer reader.Close()
	entryPath := path.Join(prefix, relative)
	directory := path.Dir(entryPath)
	var names []string
	for _, file := range reader.File {
		if strings.EqualFold(path.Dir(file.Name), directory) {
			names = append(names, path.Base(file.Name))
		}
	}
	chosen := chooseAsset(names, path.Base(relative))
	if chosen == "" {
		return nil
	}
	wanted := path.Join(directory, chosen)
	for _, file := range reader.File {
		if !strings.EqualFold(file.Name, wanted) {
			continue
		}
		stream, err := file.Open()
		if err != nil {
			return nil
		}
		content, err := io.ReadAll(io.LimitReader(stream, 2<<20))
		stream.Close()
		if err != nil {
			return nil
		}
		return decodeImage(content)
	}
	return nil
}

func chooseAsset(names []string, base string) string {
	extension := path.Ext(base)
	stem := strings.TrimSuffix(base, extension)
	prefix := strings.ToLower(stem) + "."
	lowerExtension := strings.ToLower(extension)
	best := ""
	bestScore := 0
	for _, name := range names {
		if strings.EqualFold(name, base) {
			return name
		}
		if !strings.EqualFold(path.Ext(name), extension) {
			continue
		}
		lower := strings.ToLower(name)
		if !strings.HasPrefix(lower, prefix) {
			continue
		}
		qualifiers := strings.TrimSuffix(lower[len(prefix):], lowerExtension)
		score := assetScore(qualifiers)
		if best == "" || score < bestScore {
			best, bestScore = name, score
		}
	}
	return best
}

func assetScore(qualifiers string) int {
	score := 1000
	if strings.Contains(qualifiers, "contrast-") {
		score += 500
	}
	if strings.Contains(qualifiers, "lightunplated") {
		score += 120
	}
	if strings.Contains(qualifiers, "colorful_theme") {
		score += 40
	}
	if size := qualifierNumber(qualifiers, "targetsize-"); size > 0 {
		return score + abs(size-48)
	}
	if scale := qualifierNumber(qualifiers, "scale-"); scale > 0 {
		return score + abs(44*scale/100-48)
	}
	return score
}

func qualifierNumber(qualifiers, key string) int {
	index := strings.Index(qualifiers, key)
	if index < 0 {
		return 0
	}
	value, digits := 0, 0
	for _, r := range qualifiers[index+len(key):] {
		if r < '0' || r > '9' {
			break
		}
		value = value*10 + int(r-'0')
		digits++
	}
	if digits == 0 {
		return 0
	}
	return value
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func decodeImage(content []byte) image.Image {
	img, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil
	}
	return img
}
