local M = {}

function M.check()
  vim.health.start("inkr")
  if vim.fn.has("nvim-0.10") == 1 then
    vim.health.ok("Neovim >= 0.10")
  else
    vim.health.error("Neovim 0.10+ is required (vim.system, nvim_open_term)")
  end
  local bin = require("inkr").binary()
  if not bin then
    vim.health.error("inkr binary not found", {
      "Run `:InkrBuild` inside Neovim",
      "or `go build -o bin/ ./cmd/inkr` in the plugin directory",
      "or `go install ./cmd/inkr` and make sure it is on $PATH",
      "or set `cmd` in setup()",
    })
    return
  end
  local res = vim.system({ bin, "--version" }, { text = true }):wait()
  if res.code == 0 then
    vim.health.ok(vim.trim(res.stdout) .. " (" .. bin .. ")")
  else
    vim.health.error("`" .. bin .. " --version` failed: " .. (res.stderr or ""))
  end
end

return M
