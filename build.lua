-- Automatically executed by lazy.nvim on install and update.
-- Users do not need to set `build = ...` in their plugin spec.

local root = vim.fn.fnamemodify(debug.getinfo(1, "S").source:sub(2), ":p:h")
local builder = dofile(root .. "/lua/inkr/build.lua")

local in_coroutine = coroutine.running() ~= nil
local function report(msg)
  if in_coroutine then
    pcall(coroutine.yield, { msg = msg, level = vim.log.levels.INFO })
  end
end

local ok, err = builder.run({ root = root, report = report })
if not ok then
  error("inkr build failed: " .. tostring(err))
end
