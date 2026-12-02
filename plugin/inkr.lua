if vim.g.loaded_inkr then
  return
end
vim.g.loaded_inkr = true

local function cmd(name, layout, desc)
  vim.api.nvim_create_user_command(name, function(o)
    require("inkr").open(o.args ~= "" and o.args or nil, layout)
  end, { nargs = "?", complete = "file", desc = desc })
end

cmd("Inkr", nil, "Preview Markdown with inkr (current buffer, file, or README)")
cmd("InkrFloat", "float", "Preview Markdown in a floating window")
cmd("InkrSplit", "vsplit", "Live-preview Markdown in a vertical split")
cmd("InkrTab", "tab", "Preview Markdown in a new tab")

vim.api.nvim_create_user_command("InkrToggle", function()
  require("inkr").toggle()
end, { desc = "Toggle the inkr preview for the current buffer" })

vim.api.nvim_create_user_command("InkrBuild", function()
  require("inkr").build()
end, { desc = "Build or download the inkr binary" })
