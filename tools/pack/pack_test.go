package main

import (
	"encoding/xml"
	"strings"
	"testing"
)

type xItem struct {
	Class      string  `xml:"class,attr"`
	Properties xProps  `xml:"Properties"`
	Items      []xItem `xml:"Item"`
}

type xProps struct {
	Inner []byte `xml:",innerxml"`
}

func find(items []xItem, name string) *xItem {
	for i := range items {
		if strings.Contains(string(items[i].Properties.Inner), `<string name="Name">`+name+`</string>`) {
			return &items[i]
		}
	}
	return nil
}

func TestPackTree(t *testing.T) {
	out, err := Pack("testdata/plug/default.project.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Items []xItem `xml:"Item"`
	}
	if err := xml.Unmarshal(out, &doc); err != nil {
		t.Fatalf("invalid xml: %v\n%s", err, out)
	}
	if len(doc.Items) != 1 || doc.Items[0].Class != "Script" {
		t.Fatalf("root %+v", doc.Items)
	}
	root := doc.Items[0]
	if !strings.Contains(string(root.Properties.Inner), `<string name="Name">Silk</string>`) {
		t.Fatal("root not named Silk")
	}
	if !strings.Contains(string(out), `print("main") -- ]]]]><![CDATA[> edge`) {
		t.Fatal("source with ]]> not escaped")
	}

	if s := find(root.Items, "Scanner"); s == nil || s.Class != "ModuleScript" {
		t.Fatal("Scanner missing")
	}
	ui := find(root.Items, "Ui")
	if ui == nil || ui.Class != "ModuleScript" || find(ui.Items, "Theme") == nil {
		t.Fatal("Ui folder module wrong")
	}
	pk := find(root.Items, "Packages")
	if pk == nil || pk.Class != "Folder" || find(pk.Items, "Trove") == nil || find(pk.Items, "README") != nil {
		t.Fatalf("Packages wrong %+v", pk)
	}

	panel := find(root.Items, "Panel")
	if panel == nil || panel.Class != "Frame" {
		t.Fatal("Panel model missing")
	}
	p := string(panel.Properties.Inner)
	for _, want := range []string{
		`<UDim2 name="Size"><XS>1</XS><XO>0</XO><YS>0</YS><YO>40</YO></UDim2>`,
		`<Color3 name="BackgroundColor3"><R>0.1</R><G>0.2</G><B>0.3</B></Color3>`,
		`<Vector2 name="AnchorPoint"><X>0.5</X><Y>0</Y></Vector2>`,
		`<bool name="Visible">false</bool>`,
		`<float name="BackgroundTransparency">0.25</float>`,
		`<int name="LayoutOrder">3</int>`,
	} {
		if !strings.Contains(p, want) {
			t.Errorf("missing %s in %s", want, p)
		}
	}
	title := string(find(panel.Items, "Title").Properties.Inner)
	for _, want := range []string{
		`<string name="Text">A &amp; B &lt;c&gt;</string>`,
		`<token name="TextXAlignment">0</token>`,
		`<Font name="FontFace"><Family><url>rbxasset://fonts/families/GothamSSm.json</url></Family><Weight>600</Weight><Style>Normal</Style></Font>`,
	} {
		if !strings.Contains(title, want) {
			t.Errorf("missing %s in %s", want, title)
		}
	}
	if !strings.Contains(string(find(panel.Items, "Corner").Properties.Inner), `<UDim name="CornerRadius"><S>0</S><O>8</O></UDim>`) {
		t.Error("UDim wrong")
	}
}

func TestPackLuau(t *testing.T) {
	out, err := PackLuau("testdata/plug/default.project.json")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, want := range []string{
		`local I1 = Instance.new("Script")`,
		"I1.Source = [=[\nprint(\"main\") -- ]]> edge\n]=]",
		`.Size = UDim2.new(1, 0, 0, 40)`,
		`.FontFace = Font.new("rbxasset://fonts/families/GothamSSm.json", Enum.FontWeight.SemiBold, Enum.FontStyle.Normal)`,
		`.TextXAlignment = 0`,
		"return I1\nend",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}
}
