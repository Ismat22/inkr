-- Cross-platform builder/downloader for the `inkr` CLI binary.
-- Used by the root `build.lua` (lazy.nvim), `:InkrBuild`, and first-run auto-build.

local M = {}

local REPO = "Ismat22/inkr"

local function is_windows()
  return vim.fn.has("win32") == 1 or vim.fn.has("win64") == 1
end

local function plugin_root()
  local src = debug.getinfo(1, "S").source:sub(2)
  return vim.fn.fnamemodify(src, ":p:h:h:h")
end

local function binary_path(root)
  local ext = is_windows() and ".exe" or ""
  return root .. "/bin/inkr" .. ext
end

-- Detect Go OS/arch names matching the GitHub Releases naming convention:
-- inkr-<os>-<arch>[.exe]
local function release_asset_name()
  local uname = vim.uv.os_uname()
  local sys = (uname.sysname or ""):lower()
  local os_name
  if is_windows() or sys:find("windows") or sys:find("mingw") or sys:find("msys") then
    os_name = "windows"
  elseif sys:find("darwin") then
    os_name = "darwin"
  elseif sys:find("linux") then
    os_name = "linux"
  else
    return nil
  end

  local mach = (uname.machine or ""):lower()
  local arch
  if mach == "x86_64" or mach == "amd64" then
    arch = "amd64"
  elseif mach == "aarch64" or mach == "arm64" then
    arch = "arm64"
  else
    return nil
  end

  local ext = os_name == "windows" and ".exe" or ""
  return ("inkr-%s-%s%s"):format(os_name, arch, ext)
end

-- Find the `go` binary on $PATH or in standard installation directories.
function M.find_go()
  if vim.fn.executable("go") == 1 then
    return "go"
  end
  local candidates = {}
  if is_windows() then
    local home = vim.env.USERPROFILE or ""
    local localapp = vim.env.LOCALAPPDATA or ""
    candidates = {
      "C:/Program Files/Go/bin/go.exe",
      home .. "/go/bin/go.exe",
      localapp .. "/Programs/Go/bin/go.exe",
    }
  else
    local home = vim.env.HOME or ""
    candidates = {
      "/opt/homebrew/bin/go",
      "/usr/local/go/bin/go",
      home .. "/.local/bin/go",
      home .. "/go/bin/go",
    }
  end
  for _, p in ipairs(candidates) do
    if p ~= "" and vim.fn.executable(p) == 1 then
      return p
    end
  end
  return nil
end

local function exact_git_tag(root)
  if vim.fn.executable("git") ~= 1 then
    return nil
  end
  local res = vim.system({ "git", "describe", "--exact-match", "--tags" }, { cwd = root, text = true }):wait()
  if res.code == 0 then
    local tag = vim.trim(res.stdout or "")
    if tag ~= "" then
      return tag
    end
  end
  return nil
end

-- Try downloading a prebuilt binary from GitHub Releases (public via curl,
-- or private/authenticated via `gh release download`).
local function download_release(root, tag, report)
  local asset = release_asset_name()
  if not asset then
    return false, "unsupported OS/architecture for prebuilt binary"
  end
  vim.fn.mkdir(root .. "/bin", "p")
  local dest = binary_path(root)
  local tmp = dest .. ".tmp"

  local function finalize()
    if vim.fn.filereadable(tmp) ~= 1 then
      return false
    end
    if not is_windows() then
      vim.fn.setfperm(tmp, "rwxr-xr-x")
    end
    local ok = pcall(vim.uv.fs_rename, tmp, dest)
    if not ok then
      pcall(vim.fn.delete, dest)
      ok = pcall(vim.uv.fs_rename, tmp, dest)
    end
    return ok and vim.fn.executable(dest) == 1
  end

  -- 1. Try curl against public release URL.
  if vim.fn.executable("curl") == 1 then
    local url
    if tag then
      url = ("https://github.com/%s/releases/download/%s/%s"):format(REPO, tag, asset)
    else
      url = ("https://github.com/%s/releases/latest/download/%s"):format(REPO, asset)
    end
    report("Downloading " .. asset .. " from GitHub Releases...")
    local res = vim.system({ "curl", "-fsSL", "-o", tmp, url }, { text = true }):wait()
    if res.code == 0 and finalize() then
      return true, nil
    end
    pcall(vim.fn.delete, tmp)
  end

  -- 2. Fall back to GitHub CLI (`gh`) which handles private repositories too.
  if vim.fn.executable("gh") == 1 then
    local args = { "gh", "release", "download" }
    if tag then
      table.insert(args, tag)
    end
    vim.list_extend(args, { "--repo", REPO, "--pattern", asset, "--output", tmp, "--clobber" })
    report("Downloading " .. asset .. " via gh...")
    local res = vim.system(args, { text = true }):wait()
    if res.code == 0 and finalize() then
      return true, nil
    end
    pcall(vim.fn.delete, tmp)
  end

  return false, "prebuilt release binary unavailable"
end

local function build_from_source(root, report)
  local go_bin = M.find_go()
  if not go_bin then
    return false, "Go toolchain not found on $PATH or standard install locations"
  end
  vim.fn.mkdir(root .. "/bin", "p")
  local dest = binary_path(root)
  report("Building inkr from source with " .. go_bin .. "...")
  local res = vim.system({ go_bin, "build", "-o", dest, "./cmd/inkr" }, { cwd = root, text = true }):wait()
  if res.code ~= 0 then
    return false, vim.trim(res.stderr or res.stdout or "go build failed")
  end
  if is_windows() then
    -- Clean up any stale extensionless binary left by earlier Makefile builds.
    pcall(vim.fn.delete, root .. "/bin/inkr")
  end
  return true, nil
end

--- Build or download the `inkr` binary synchronously.
---@param opts? { root?: string, report?: fun(msg: string) }
---@return boolean ok, string|nil err
function M.run(opts)
  opts = opts or {}
  local root = opts.root or plugin_root()
  local report = opts.report or function() end

  local tag = exact_git_tag(root)
  if tag then
    -- Pinned to a tagged release: prefer instant prebuilt download, fall back to source.
    local ok = download_release(root, tag, report)
    if ok then
      report("inkr ready (" .. tag .. ")")
      return true, nil
    end
    local bok, berr = build_from_source(root, report)
    if bok then
      report("inkr built from source")
      return true, nil
    end
    return false, berr
  end

  -- Tracking a branch (e.g. main): prefer compiling exact checkout, fall back to latest release.
  local bok, berr = build_from_source(root, report)
  if bok then
    report("inkr built from source")
    return true, nil
  end
  local dok = download_release(root, nil, report)
  if dok then
    report("inkr downloaded from latest GitHub Release")
    return true, nil
  end
  return false, berr
end

--- Build asynchronously from inside an interactive Neovim session.
---@param cb? fun(ok: boolean, err: string|nil)
function M.run_async(cb)
  local root = plugin_root()
  local go_bin = M.find_go()
  local tag = exact_git_tag(root)

  local function finish(ok, err)
    vim.schedule(function()
      if cb then
        cb(ok, err)
      end
    end)
  end

  if not tag and go_bin then
    vim.fn.mkdir(root .. "/bin", "p")
    local dest = binary_path(root)
    vim.system({ go_bin, "build", "-o", dest, "./cmd/inkr" }, { cwd = root, text = true }, function(res)
      if res.code == 0 then
        if is_windows() then
          vim.schedule(function()
            pcall(vim.fn.delete, root .. "/bin/inkr")
          end)
        end
        finish(true, nil)
      else
        finish(false, vim.trim(res.stderr or res.stdout or "go build failed"))
      end
    end)
    return
  end

  -- Fall back to full strategy (release download + source fallback).
  vim.schedule(function()
    local ok, err = M.run({ root = root })
    if cb then
      cb(ok, err)
    end
  end)
end

return M
