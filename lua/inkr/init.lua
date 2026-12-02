-- inkr.nvim: preview Markdown rendered by the `inkr` CLI inside Neovim.
--
-- The CLI writes ANSI-colored output; we feed it to a terminal buffer created
-- with nvim_open_term(), which interprets the colors natively. No job is
-- left running, so the preview is a plain scrollable, searchable buffer.

local M = {}

M.config = {
  cmd = nil, -- path to the inkr binary; nil = plugin's bin/inkr, then $PATH
  layout = "float", -- "float" | "vsplit" | "split" | "tab"
  max_width = 100, -- cap on rendered text width (columns); false = fill the window
  margin = 2,
  live = true, -- re-render on edits (buffer sources) and on resize
  debounce = 150, -- ms
  float = { width = 0.8, height = 0.85, border = "rounded" },
  args = {}, -- extra CLI args, e.g. { "--code-theme", "dracula" }
  keys = { close = { "q", "<Esc>" }, next_heading = "]]", prev_heading = "[[" },
}

-- Active previews, keyed by preview window id.
local previews = {}
local augroup = vim.api.nvim_create_augroup("inkr", { clear = true })

local function notify(msg, level)
  vim.notify("inkr: " .. msg, level or vim.log.levels.INFO)
end

local function plugin_root()
  local src = debug.getinfo(1, "S").source:sub(2)
  return vim.fn.fnamemodify(src, ":p:h:h:h")
end

function M.binary()
  if M.config.cmd then
    return vim.fn.executable(M.config.cmd) == 1 and M.config.cmd or nil
  end
  local ext = vim.fn.has("win32") == 1 and ".exe" or ""
  local bundled = plugin_root() .. "/bin/inkr" .. ext
  if vim.fn.executable(bundled) == 1 then
    return bundled
  end
  if vim.fn.executable("inkr") == 1 then
    return "inkr"
  end
  return nil
end

local function is_markdown(buf)
  local ft = vim.bo[buf].filetype
  return ft == "markdown" or ft == "markdown.mdx" or ft == "vimwiki" or ft == "quarto"
end

local function find_readme(dir)
  local found = vim.fs.find(function(name)
    local n = name:lower()
    return n == "readme.md" or n == "readme.markdown" or n == "readme"
  end, { path = dir, limit = 1, type = "file" })
  return found[1]
end

-- Resolve what to preview: an explicit path, the current Markdown buffer,
-- or the project's README.
local function resolve_source(arg)
  if arg and arg ~= "" then
    local path = vim.fn.fnamemodify(vim.fn.expand(arg), ":p")
    if vim.fn.isdirectory(path) == 1 then
      path = find_readme(path)
      if not path then
        notify("no README in " .. arg, vim.log.levels.WARN)
        return nil
      end
    elseif vim.fn.filereadable(path) == 0 then
      notify("cannot read " .. arg, vim.log.levels.ERROR)
      return nil
    end
    return { path = path, name = vim.fn.fnamemodify(path, ":~:.") }
  end
  local buf = vim.api.nvim_get_current_buf()
  if is_markdown(buf) then
    local name = vim.api.nvim_buf_get_name(buf)
    return { buf = buf, name = name ~= "" and vim.fn.fnamemodify(name, ":~:.") or "[markdown]" }
  end
  local readme = find_readme(vim.fn.getcwd())
  if readme then
    return { path = readme, name = vim.fn.fnamemodify(readme, ":~:.") }
  end
  notify("current buffer is not Markdown and no README was found", vim.log.levels.WARN)
  return nil
end

local function open_window(layout, title)
  local buf = vim.api.nvim_create_buf(false, true)
  local win
  if layout == "float" then
    local f = M.config.float
    local cols, lines = vim.o.columns, vim.o.lines - vim.o.cmdheight
    local w = math.floor(cols * f.width)
    local h = math.floor(lines * f.height)
    win = vim.api.nvim_open_win(buf, true, {
      relative = "editor",
      width = w,
      height = h,
      row = math.floor((lines - h) / 2) - 1,
      col = math.floor((cols - w) / 2),
      style = "minimal",
      border = f.border,
      title = " " .. title .. " ",
      title_pos = "center",
    })
  else
    local cmd = ({ vsplit = "botright vsplit", split = "botright split", tab = "tabnew" })[layout]
    vim.cmd(cmd or "botright vsplit")
    win = vim.api.nvim_get_current_win()
    vim.api.nvim_win_set_buf(win, buf)
  end
  local wo = vim.wo[win]
  wo.number, wo.relativenumber, wo.signcolumn = false, false, "no"
  wo.wrap, wo.spell, wo.list, wo.cursorline = false, false, false, false
  wo.foldcolumn, wo.statuscolumn = "0", ""
  return win
end

local function heading_jump(win, dir)
  local p = previews[win]
  if not p or not p.headings then
    return
  end
  local cur = vim.api.nvim_win_get_cursor(win)[1]
  local target
  if dir > 0 then
    for _, l in ipairs(p.headings) do
      if l > cur then
        target = l
        break
      end
    end
  else
    for i = #p.headings, 1, -1 do
      if p.headings[i] < cur then
        target = p.headings[i]
        break
      end
    end
  end
  if target then
    vim.api.nvim_win_set_cursor(win, { target, 0 })
    vim.cmd("normal! zt")
  end
end

local function set_keymaps(buf, win)
  local opts = { buffer = buf, nowait = true, silent = true }
  for _, k in ipairs(M.config.keys.close or {}) do
    vim.keymap.set("n", k, function()
      M.close(win)
    end, opts)
  end
  if M.config.keys.next_heading then
    vim.keymap.set("n", M.config.keys.next_heading, function()
      heading_jump(win, 1)
    end, opts)
  end
  if M.config.keys.prev_heading then
    vim.keymap.set("n", M.config.keys.prev_heading, function()
      heading_jump(win, -1)
    end, opts)
  end
end

-- Swap fresh rendered output into the preview window.
local function show(win, output, headings)
  local p = previews[win]
  if not p or not vim.api.nvim_win_is_valid(win) then
    return
  end
  local view = vim.api.nvim_win_call(win, vim.fn.winsaveview)
  local old = vim.api.nvim_win_get_buf(win)

  local buf = vim.api.nvim_create_buf(false, true)
  vim.api.nvim_win_set_buf(win, buf)
  local chan = vim.api.nvim_open_term(buf, {})
  vim.api.nvim_chan_send(chan, (output:gsub("\r?\n", "\r\n")))
  vim.bo[buf].bufhidden = "wipe"
  vim.b[buf].inkr_preview = true
  set_keymaps(buf, win)
  if old ~= buf and vim.api.nvim_buf_is_valid(old) and old ~= p.source_buf then
    pcall(vim.api.nvim_buf_delete, old, { force = true })
  end

  -- The terminal grid is flushed on the next redraw; restore the view after.
  vim.defer_fn(function()
    if not vim.api.nvim_win_is_valid(win) or vim.api.nvim_win_get_buf(win) ~= buf then
      return
    end
    p.headings = headings
    vim.api.nvim_win_call(win, function()
      if p.rendered_once then
        view.topline = math.min(view.topline, vim.api.nvim_buf_line_count(buf))
        vim.fn.winrestview(view)
      else
        vim.fn.winrestview({ topline = 1, lnum = 1, col = 0 })
      end
    end)
    p.rendered_once = true
  end, 20)
end

local function render(win)
  local p = previews[win]
  local bin = M.binary()
  if not p or not bin or not vim.api.nvim_win_is_valid(win) then
    return
  end
  local width = vim.api.nvim_win_get_width(win)
  if M.config.max_width then
    width = math.min(width, M.config.max_width)
  end
  local cmd = {
    bin,
    "--color=always",
    "--pager=never",
    "--no-hyperlinks",
    "--emit-headings",
    "--width=" .. width,
    "--margin=" .. M.config.margin,
    "--theme=" .. (vim.o.background == "light" and "light" or "dark"),
  }
  vim.list_extend(cmd, M.config.args)

  local opts = { text = true }
  if p.source_buf then
    if not vim.api.nvim_buf_is_valid(p.source_buf) then
      return M.close(win)
    end
    table.insert(cmd, "-")
    opts.stdin = vim.api.nvim_buf_get_lines(p.source_buf, 0, -1, false)
    -- Relative links/images resolve against the file's directory.
    local name = vim.api.nvim_buf_get_name(p.source_buf)
    if name ~= "" then
      opts.cwd = vim.fn.fnamemodify(name, ":h")
    end
  else
    table.insert(cmd, p.path)
  end

  p.seq = (p.seq or 0) + 1
  local seq = p.seq
  vim.system(cmd, opts, function(res)
    vim.schedule(function()
      if previews[win] ~= p or p.seq ~= seq then
        return -- a newer render superseded this one
      end
      if res.code ~= 0 then
        notify(vim.trim(res.stderr or "render failed"), vim.log.levels.ERROR)
        return
      end
      local headings = {}
      local ok, decoded = pcall(vim.json.decode, res.stderr or "")
      if ok and type(decoded) == "table" then
        for _, h in ipairs(decoded) do
          table.insert(headings, h.line + 1)
        end
      end
      show(win, res.stdout or "", headings)
    end)
  end)
end

local function schedule_render(win)
  local p = previews[win]
  if not p then
    return
  end
  if p.timer then
    p.timer:stop()
  else
    p.timer = vim.uv.new_timer()
  end
  p.timer:start(M.config.debounce, 0, function()
    vim.schedule(function()
      render(win)
    end)
  end)
end

function M.close(win)
  win = win or vim.api.nvim_get_current_win()
  local p = previews[win]
  if not p then
    return
  end
  previews[win] = nil
  if p.timer then
    p.timer:stop()
    p.timer:close()
  end
  pcall(vim.api.nvim_del_augroup_by_id, p.group)
  if vim.api.nvim_win_is_valid(win) then
    if #vim.api.nvim_tabpage_list_wins(0) > 1 or vim.api.nvim_win_get_config(win).relative ~= "" then
      pcall(vim.api.nvim_win_close, win, true)
    else
      vim.cmd("enew")
    end
  end
end

--- Build or download the bundled `inkr` binary asynchronously.
---@param cb? fun(ok: boolean)
function M.build(cb)
  notify("building inkr binary...")
  require("inkr.build").run_async(function(ok, err)
    if ok then
      notify("inkr binary ready")
    else
      notify("build failed: " .. tostring(err), vim.log.levels.ERROR)
    end
    if cb then
      cb(ok)
    end
  end)
end

--- Open a preview.
---@param arg string|nil file or directory; nil = current buffer or README
---@param layout string|nil overrides config.layout
function M.open(arg, layout)
  if not M.binary() then
    if M.config.cmd then
      notify("configured cmd not executable: " .. M.config.cmd, vim.log.levels.ERROR)
      return
    end
    M.build(function(ok)
      if ok and M.binary() then
        M.open(arg, layout)
      end
    end)
    return
  end
  local src = resolve_source(arg)
  if not src then
    return
  end
  layout = layout or M.config.layout
  local origin = vim.api.nvim_get_current_win()
  local win = open_window(layout, src.name)
  local group = vim.api.nvim_create_augroup("inkr_preview_" .. win, { clear = true })
  previews[win] = { source_buf = src.buf, path = src.path, group = group }

  if M.config.live then
    if src.buf then
      vim.api.nvim_create_autocmd({ "TextChanged", "TextChangedI", "BufWritePost" }, {
        group = group,
        buffer = src.buf,
        callback = function()
          schedule_render(win)
        end,
      })
    else
      vim.api.nvim_create_autocmd("BufWritePost", {
        group = group,
        pattern = src.path,
        callback = function()
          schedule_render(win)
        end,
      })
    end
    vim.api.nvim_create_autocmd({ "WinResized", "VimResized", "OptionSet" }, {
      group = group,
      callback = function(ev)
        if ev.event == "OptionSet" and ev.match ~= "background" then
          return
        end
        schedule_render(win)
      end,
    })
  end
  vim.api.nvim_create_autocmd("WinClosed", {
    group = group,
    pattern = tostring(win),
    callback = function()
      M.close(win)
    end,
  })

  render(win)
  -- Split layouts are for live side-by-side editing: return to the source.
  if layout ~= "float" and layout ~= "tab" and src.buf and vim.api.nvim_win_is_valid(origin) then
    vim.api.nvim_set_current_win(origin)
  end
end

--- Toggle a preview of the current buffer.
function M.toggle(layout)
  for win, p in pairs(previews) do
    if p.source_buf == vim.api.nvim_get_current_buf() or win == vim.api.nvim_get_current_win() then
      return M.close(win)
    end
  end
  M.open(nil, layout)
end

function M.setup(opts)
  M.config = vim.tbl_deep_extend("force", M.config, opts or {})
end

return M
