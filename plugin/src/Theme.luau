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
	Base = Color3.fromHex("0b0b0c"),
	Surface = Color3.fromHex("131315"),
	Raised = Color3.fromHex("26262a"),
	Line = Color3.fromHex("29292d"),
	Text = Color3.fromHex("f4f4f5"),
	Muted = Color3.fromHex("a1a1a8"),
	Faint = Color3.fromHex("66666d"),
	Accent = Color3.fromHex("f4f4f5"),
	AccentInk = Color3.fromHex("0b0b0c"),
	Ok = Color3.fromHex("8fdcb0"),
	Bad = Color3.fromHex("ff8f8f"),
	Wait = Color3.fromHex("f2c879"),
	SheenA = Color3.fromHex("ffffff"),
	SheenB = Color3.fromHex("b4b4ba"),
	SheenC = Color3.fromHex("ffffff"),
}

local Light: Palette = {
	Base = Color3.fromHex("fafafa"),
	Surface = Color3.fromHex("ffffff"),
	Raised = Color3.fromHex("e8e8ea"),
	Line = Color3.fromHex("e4e4e7"),
	Text = Color3.fromHex("0b0b0c"),
	Muted = Color3.fromHex("55555c"),
	Faint = Color3.fromHex("a1a1a8"),
	Accent = Color3.fromHex("0b0b0c"),
	AccentInk = Color3.fromHex("ffffff"),
	Ok = Color3.fromHex("138a55"),
	Bad = Color3.fromHex("c62f3f"),
	Wait = Color3.fromHex("a36508"),
	SheenA = Color3.fromHex("ffffff"),
	SheenB = Color3.fromHex("ffffff"),
	SheenC = Color3.fromHex("ffffff"),
}

local Accents = {
	red = { Dark = { "e5484d", "ffffff", "ffb07a" }, Light = { "c62f3f", "ffffff", "c2410c" } },
	blue = { Dark = { "4c8dff", "ffffff" }, Light = { "2563eb", "ffffff" } },
	purple = { Dark = { "9b7bff", "ffffff" }, Light = { "7c4dff", "ffffff" } },
	pink = { Dark = { "f472b6", "0b0b0c" }, Light = { "db2777", "ffffff" } },
}

local function Current(Accent : string?): Palette
	local IsLight = settings().Studio.Theme.Name == "Light"
	local Base = if IsLight then Light else Dark
	local Picked = Accents[Accent or "red"]
	if not Picked then
		return Base
	end

	local Colors = if IsLight then Picked.Light else Picked.Dark
	local Out = table.clone(Base)
	Out.Accent = Color3.fromHex(Colors[1])
	Out.AccentInk = Color3.fromHex(Colors[2])
	Out.Bad = if Colors[3] then Color3.fromHex(Colors[3]) else Base.Bad
	return Out
end

return table.freeze({
	Current = Current,
	Dark = Dark,
	Light = Light,
})
