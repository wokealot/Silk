export type Palette = {
	Base: Color3,
	Surface: Color3,
	Raised: Color3,
	Line: Color3,
	Text: Color3,
	Muted: Color3,
	Faint: Color3,
	Accent: Color3,
	AccentInk: Color3,
	Ok: Color3,
	Bad: Color3,
	Wait: Color3,
	SheenA: Color3,
	SheenB: Color3,
	SheenC: Color3,
}

local Dark: Palette = {
	Base = Color3.fromHex("16131d"),
	Surface = Color3.fromHex("1e1a27"),
	Raised = Color3.fromHex("2c2638"),
	Line = Color3.fromHex("342d40"),
	Text = Color3.fromHex("efe9f4"),
	Muted = Color3.fromHex("a39ab1"),
	Faint = Color3.fromHex("6f6680"),
	Accent = Color3.fromHex("cbbcff"),
	AccentInk = Color3.fromHex("1d1530"),
	Ok = Color3.fromHex("8fe3b6"),
	Bad = Color3.fromHex("ff96a3"),
	Wait = Color3.fromHex("f5c97a"),
	SheenA = Color3.fromHex("cbbcff"),
	SheenB = Color3.fromHex("ffd9ea"),
	SheenC = Color3.fromHex("bdeeff"),
}

local Light: Palette = {
	Base = Color3.fromHex("f7f4fa"),
	Surface = Color3.fromHex("ffffff"),
	Raised = Color3.fromHex("e9e2f3"),
	Line = Color3.fromHex("e1d8eb"),
	Text = Color3.fromHex("1d1726"),
	Muted = Color3.fromHex("6c627d"),
	Faint = Color3.fromHex("a59cb3"),
	Accent = Color3.fromHex("6a4fd8"),
	AccentInk = Color3.fromHex("ffffff"),
	Ok = Color3.fromHex("138a55"),
	Bad = Color3.fromHex("c8334a"),
	Wait = Color3.fromHex("a36508"),
	SheenA = Color3.fromHex("8a72f0"),
	SheenB = Color3.fromHex("e889b5"),
	SheenC = Color3.fromHex("4fb6dc"),
}

local function Current(): Palette
	if settings().Studio.Theme.Name == "Light" then
		return Light
	end

	return Dark
end

return table.freeze({
	Current = Current,
	Dark = Dark,
	Light = Light,
})
