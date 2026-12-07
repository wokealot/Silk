local Maps = { "ColorMapContent", "ColorMap", "NormalMapContent", "NormalMap", "MetalnessMapContent", "MetalnessMap", "RoughnessMapContent", "RoughnessMap" }
local Sky = { "SkyboxBk", "SkyboxDn", "SkyboxFt", "SkyboxLf", "SkyboxRt", "SkyboxUp", "SunTextureId", "MoonTextureId" }

return table.freeze({
	Animation = {
		Animation = { "AnimationId" },
	},
	Sound = {
		Sound = { "AudioContent", "SoundId" },
	},
	Mesh = {
		MeshPart = { "MeshContent", "MeshId" },
		SpecialMesh = { "MeshContent", "MeshId" },
		FileMesh = { "MeshContent", "MeshId" },
		CharacterMesh = { "MeshId" },
	},
	Image = {
		Decal = { "ColorMapContent", "TextureContent", "Texture" },
		Texture = { "ColorMapContent", "TextureContent", "Texture" },
		ImageLabel = { "ImageContent", "Image" },
		ImageButton = { "ImageContent", "Image" },
		ParticleEmitter = { "TextureContent", "Texture" },
		Beam = { "TextureContent", "Texture" },
		Trail = { "TextureContent", "Texture" },
		MeshPart = { "TextureContent", "TextureID" },
		SpecialMesh = { "TextureContent", "TextureId" },
		FileMesh = { "TextureContent", "TextureId" },
		SurfaceAppearance = Maps,
		MaterialVariant = Maps,
		ScrollingFrame = { "TopImageContent", "TopImage", "MidImageContent", "MidImage", "BottomImageContent", "BottomImage" },
		ImageHandleAdornment = { "Image" },
		Shirt = { "ShirtTemplate" },
		Pants = { "PantsTemplate" },
		ShirtGraphic = { "Graphic" },
		Tool = { "TextureContent", "TextureId" },
		Sky = Sky,
	},
})
