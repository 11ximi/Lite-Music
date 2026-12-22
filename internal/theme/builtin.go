package theme

// 内置中性主题采用 Arc / Zen 风格：柔和外层壳层（Sidebar）托起略微抬升的内容工作区（Page）与卡片（Surface）。
var Light = Theme{
	ID: "light", Name: "Arc Light", Appearance: "light",
	Page: "#F8F9FB", Sidebar: "#E6EEF1", Surface: "#FFFFFF", Raise: "#EDF2F5",
	Border: "", Text: "#16181D", Muted: "#5C606C", Accent: "#3B66F5", Selection: "#E3EBFF",
	Success: "#238F5E", Warning: "#B86E00", Danger: "#D9383E",
}

var Dark = Theme{
	ID: "dark", Name: "Arc Dark", Appearance: "dark",
	Page: "#1B1D26", Sidebar: "#0B151A", Surface: "#272B36", Raise: "#313643",
	Border: "", Text: "#ECEDF1", Muted: "#8E92A0", Accent: "#5E8BFF", Selection: "#1E2942",
	Success: "#3ECF8E", Warning: "#F5A524", Danger: "#FF646A",
}
