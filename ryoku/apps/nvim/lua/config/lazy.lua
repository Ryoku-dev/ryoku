local lazypath = vim.fn.stdpath("data") .. "/lazy/lazy.nvim"

if not (vim.uv or vim.loop).fs_stat(lazypath) then
  -- nothing is drawn while git runs, so a first start looked like a dead window.
  vim.cmd.redraw()
  vim.api.nvim_echo({ { "First start: downloading the editor's plugins, this can take a minute" } }, false, {})
  vim.cmd.redraw()

  local lazyrepo = "https://github.com/folke/lazy.nvim.git"
  vim.fn.system({
    "git",
    "clone",
    "--filter=blob:none",
    "--branch=stable",
    lazyrepo,
    lazypath,
  })
  if vim.v.shell_error ~= 0 then
    -- offline: open the file in plain Neovim, the next start tries again.
    vim.fn.delete(lazypath, "rf")
    vim.schedule(function()
      vim.notify("Could not download the editor's plugins, the next start tries again", vim.log.levels.WARN)
    end)
    return
  end
end

vim.opt.rtp:prepend(lazypath)

require("lazy").setup({
  spec = {
    { "LazyVim/LazyVim", import = "lazyvim.plugins" },
    { import = "plugins" },
  },
  defaults = {
    lazy = false,
    version = false,
  },
  install = {
    colorscheme = { "tokyonight", "habamax" },
  },
  checker = {
    enabled = true,
    notify = false,
  },
  performance = {
    rtp = {
      disabled_plugins = {
        "gzip",
        "tarPlugin",
        "tohtml",
        "tutor",
        "zipPlugin",
      },
    },
  },
})
