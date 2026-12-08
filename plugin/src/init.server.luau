local RunService = game:GetService("RunService")

if not RunService:IsEdit() then
	return
end

local Faye = require(script.Packages.Faye)
local Trove = require(script.Packages.Trove)
local Ui = require(script.Ui)

local Version = "2.2.0"

local Cleaner = Trove.new()
local Toolbar = plugin:CreateToolbar("Silk")
local Button = Toolbar:CreateButton("Silk", "Open the Silk panel", "rbxassetid://122444278167847")
local Widget = plugin:CreateDockWidgetPluginGuiAsync("Silk", DockWidgetPluginGuiInfo.new(Enum.InitialDockState.Right, false, false, 330, 640, 300, 560))

Widget.Title = "Silk"
Widget.ZIndexBehavior = Enum.ZIndexBehavior.Sibling
Widget.Name = "Silk"
Button.ClickableWhenViewportHidden = true

Cleaner:Connect(Button.Click, function()
	Widget.Enabled = not Widget.Enabled
end)

Cleaner:Connect(Widget:GetPropertyChangedSignal("Enabled"), function()
	Button:SetActive(Widget.Enabled)
end)

local Thread = Faye.new()
Cleaner:Add(function()
	Thread:Destroy()
end)

Ui.Mount(Widget, plugin, Thread, Cleaner, Version)

plugin.Unloading:Once(function()
	Cleaner:Destroy()
end)
