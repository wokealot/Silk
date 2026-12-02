package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type prop struct {
	Name, XML, Luau string
}

type node struct {
	Name     string
	Class    string
	Props    []prop
	Source   string
	Children []*node
}

var fontWeights = map[string]int{
	"Thin": 100, "ExtraLight": 200, "Light": 300, "Regular": 400, "Medium": 500,
	"SemiBold": 600, "Bold": 700, "ExtraBold": 800, "Heavy": 900,
}

func esc(s string) string {
	var b bytes.Buffer
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func num(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func scriptNode(name, class, path string) (*node, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	cdata := "<![CDATA[" + strings.ReplaceAll(string(src), "]]>", "]]]]><![CDATA[>") + "]]>"
	return &node{Name: name, Class: class, Source: string(src), Props: []prop{{"Source", `<ProtectedString name="Source">` + cdata + `</ProtectedString>`, ""}}}, nil
}

func scriptKind(file string) (string, string, bool) {
	switch {
	case strings.HasSuffix(file, ".server.luau"):
		return strings.TrimSuffix(file, ".server.luau"), "Script", true
	case strings.HasSuffix(file, ".client.luau"):
		return strings.TrimSuffix(file, ".client.luau"), "LocalScript", true
	case strings.HasSuffix(file, ".luau"):
		return strings.TrimSuffix(file, ".luau"), "ModuleScript", true
	}
	return "", "", false
}

func fromPath(name, path string) (*node, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		base := filepath.Base(path)
		if strings.HasSuffix(base, ".model.json") {
			return modelFile(path)
		}
		if _, class, ok := scriptKind(base); ok {
			return scriptNode(name, class, path)
		}
		return nil, fmt.Errorf("unsupported file %s", path)
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	dir := &node{Name: name, Class: "Folder"}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if init, class, ok := scriptKind(e.Name()); ok && init == "init" {
			n, err := scriptNode(name, class, filepath.Join(path, e.Name()))
			if err != nil {
				return nil, err
			}
			dir.Class, dir.Props, dir.Source = n.Class, n.Props, n.Source
		}
	}

	for _, e := range entries {
		full := filepath.Join(path, e.Name())
		var child *node
		switch {
		case e.IsDir():
			child, err = fromPath(e.Name(), full)
		case strings.HasSuffix(e.Name(), ".model.json"):
			child, err = modelFile(full)
		default:
			n, _, ok := scriptKind(e.Name())
			if !ok || n == "init" {
				continue
			}
			child, err = fromPath(n, full)
		}
		if err != nil {
			return nil, err
		}
		dir.Children = append(dir.Children, child)
	}
	return dir, nil
}

type model struct {
	Name       string                     `json:"name"`
	ClassName  string                     `json:"className"`
	Properties map[string]json.RawMessage `json:"properties"`
	Children   []model                    `json:"children"`
}

func modelFile(path string) (*node, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m model
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if m.Name == "" {
		m.Name = strings.TrimSuffix(filepath.Base(path), ".model.json")
	}
	return fromModel(m)
}

func fromModel(m model) (*node, error) {
	n := &node{Name: m.Name, Class: m.ClassName}
	keys := make([]string, 0, len(m.Properties))
	for k := range m.Properties {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		x, l, err := property(k, m.Properties[k])
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", m.Name, k, err)
		}
		n.Props = append(n.Props, prop{k, x, l})
	}
	for _, c := range m.Children {
		child, err := fromModel(c)
		if err != nil {
			return nil, err
		}
		n.Children = append(n.Children, child)
	}
	return n, nil
}

func property(name string, raw json.RawMessage) (string, string, error) {
	var typed map[string]json.RawMessage
	if err := json.Unmarshal(raw, &typed); err != nil || len(typed) != 1 {
		return "", "", fmt.Errorf("use the explicit {\"Type\": value} form")
	}
	for kind, v := range typed {
		switch kind {
		case "String":
			var s string
			json.Unmarshal(v, &s)
			return fmt.Sprintf(`<string name="%s">%s</string>`, name, esc(s)), strconv.Quote(s), nil
		case "Bool":
			var b bool
			json.Unmarshal(v, &b)
			return fmt.Sprintf(`<bool name="%s">%t</bool>`, name, b), strconv.FormatBool(b), nil
		case "Float32", "Float64", "Int32", "Int64", "Enum":
			var f float64
			json.Unmarshal(v, &f)
			tag := map[string]string{"Float32": "float", "Float64": "double", "Int32": "int", "Int64": "int64", "Enum": "token"}[kind]
			return fmt.Sprintf(`<%s name="%s">%s</%s>`, tag, name, num(f), tag), num(f), nil
		case "UDim2":
			var u [2][2]float64
			if err := json.Unmarshal(v, &u); err != nil {
				return "", "", err
			}
			return fmt.Sprintf(`<UDim2 name="%s"><XS>%s</XS><XO>%s</XO><YS>%s</YS><YO>%s</YO></UDim2>`, name, num(u[0][0]), num(u[0][1]), num(u[1][0]), num(u[1][1])),
				fmt.Sprintf("UDim2.new(%s, %s, %s, %s)", num(u[0][0]), num(u[0][1]), num(u[1][0]), num(u[1][1])), nil
		case "UDim":
			var u [2]float64
			if err := json.Unmarshal(v, &u); err != nil {
				return "", "", err
			}
			return fmt.Sprintf(`<UDim name="%s"><S>%s</S><O>%s</O></UDim>`, name, num(u[0]), num(u[1])), fmt.Sprintf("UDim.new(%s, %s)", num(u[0]), num(u[1])), nil
		case "Color3":
			var c [3]float64
			if err := json.Unmarshal(v, &c); err != nil {
				return "", "", err
			}
			return fmt.Sprintf(`<Color3 name="%s"><R>%s</R><G>%s</G><B>%s</B></Color3>`, name, num(c[0]), num(c[1]), num(c[2])), fmt.Sprintf("Color3.new(%s, %s, %s)", num(c[0]), num(c[1]), num(c[2])), nil
		case "Vector2":
			var c [2]float64
			if err := json.Unmarshal(v, &c); err != nil {
				return "", "", err
			}
			return fmt.Sprintf(`<Vector2 name="%s"><X>%s</X><Y>%s</Y></Vector2>`, name, num(c[0]), num(c[1])), fmt.Sprintf("Vector2.new(%s, %s)", num(c[0]), num(c[1])), nil
		case "Font":
			var f struct{ Family, Weight, Style string }
			if err := json.Unmarshal(v, &f); err != nil {
				return "", "", err
			}
			w, ok := fontWeights[f.Weight]
			if !ok {
				w = 400
			}
			if f.Style == "" {
				f.Style = "Normal"
			}
			return fmt.Sprintf(`<Font name="%s"><Family><url>%s</url></Family><Weight>%d</Weight><Style>%s</Style></Font>`, name, esc(f.Family), w, f.Style),
				fmt.Sprintf("Font.new(%s, Enum.FontWeight.%s, Enum.FontStyle.%s)", strconv.Quote(f.Family), weightName(w), f.Style), nil
		}
		return "", "", fmt.Errorf("unsupported type %s", kind)
	}
	return "", "", nil
}

func fromTree(name string, tree map[string]json.RawMessage, base string) (*node, error) {
	var n *node
	if raw, ok := tree["$path"]; ok {
		var p string
		json.Unmarshal(raw, &p)
		var err error
		if n, err = fromPath(name, filepath.Join(base, p)); err != nil {
			return nil, err
		}
	} else {
		class := "Folder"
		if raw, ok := tree["$className"]; ok {
			json.Unmarshal(raw, &class)
		}
		n = &node{Name: name, Class: class}
	}

	keys := make([]string, 0, len(tree))
	for k := range tree {
		if !strings.HasPrefix(k, "$") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		var sub map[string]json.RawMessage
		if err := json.Unmarshal(tree[k], &sub); err != nil {
			return nil, err
		}
		child, err := fromTree(k, sub, base)
		if err != nil {
			return nil, err
		}
		n.Children = append(n.Children, child)
	}
	return n, nil
}

func write(b *bytes.Buffer, n *node, ref *int) {
	*ref++
	fmt.Fprintf(b, `<Item class="%s" referent="RBX%d"><Properties><string name="Name">%s</string>`, n.Class, *ref, esc(n.Name))
	for _, p := range n.Props {
		b.WriteString(p.XML)
	}
	b.WriteString("</Properties>")
	for _, c := range n.Children {
		write(b, c, ref)
	}
	b.WriteString("</Item>")
}

func weightName(w int) string {
	for k, v := range fontWeights {
		if v == w {
			return k
		}
	}
	return "Regular"
}

func longString(s string) string {
	eq := ""
	for strings.Contains(s, "]"+eq+"]") {
		eq += "="
	}
	return "[" + eq + "[\n" + s + "]" + eq + "]"
}

func writeLuau(b *bytes.Buffer, n *node, parent string, id *int) {
	*id++
	v := fmt.Sprintf("I%d", *id)
	fmt.Fprintf(b, "local %s = Instance.new(%q)\n%s.Name = %s\n", v, n.Class, v, strconv.Quote(n.Name))
	if n.Class == "Script" || n.Class == "ModuleScript" || n.Class == "LocalScript" {
		fmt.Fprintf(b, "%s.Source = %s\n", v, longString(n.Source))
	}
	for _, p := range n.Props {
		if p.Luau != "" {
			fmt.Fprintf(b, "%s.%s = %s\n", v, p.Name, p.Luau)
		}
	}
	if parent != "" {
		fmt.Fprintf(b, "%s.Parent = %s\n", v, parent)
	}
	for _, c := range n.Children {
		writeLuau(b, c, v, id)
	}
}

func load(project string) (*node, error) {
	raw, err := os.ReadFile(project)
	if err != nil {
		return nil, err
	}
	var p struct {
		Name string                     `json:"name"`
		Tree map[string]json.RawMessage `json:"tree"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	return fromTree(p.Name, p.Tree, filepath.Dir(project))
}

func PackLuau(project string) ([]byte, error) {
	root, err := load(project)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("local function Build()\n")
	id := 0
	writeLuau(&b, root, "", &id)
	b.WriteString("return I1\nend\n")
	return b.Bytes(), nil
}

func Pack(project string) ([]byte, error) {
	root, err := load(project)
	if err != nil {
		return nil, err
	}

	var b bytes.Buffer
	b.WriteString(`<roblox xmlns:xmime="http://www.w3.org/2005/05/xmlmime" version="4">`)
	ref := 0
	write(&b, root, &ref)
	b.WriteString("</roblox>")
	return b.Bytes(), nil
}

func main() {
	project, out := "plugin/default.project.json", "Silk.rbxmx"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if len(os.Args) > 2 {
		project = os.Args[2]
	}
	pack := Pack
	if strings.HasSuffix(out, ".luau") {
		pack = PackLuau
	}
	b, err := pack(project)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pack:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(out, b, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "pack:", err)
		os.Exit(1)
	}
	fmt.Println("wrote", out)
}
