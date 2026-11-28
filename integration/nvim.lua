-- Neovim integration for slotr (no plugin needed).
-- slotr is called with the current file and the *unsaved* buffer contents on stdin.
-- With no terminal attached it opens itself in the best panel: this nvim (snacks float) via $NVIM,
-- else rex, else kitty; see `slotr doctor`.

local function run(task)
	local file = vim.api.nvim_buf_get_name(0)
	local cmd = { "slotr", "run" }
	if task then
		table.insert(cmd, task)
	end
	local stdin
	if file ~= "" then
		vim.list_extend(cmd, { "--file", file, "--stdin" })
		stdin = table.concat(vim.api.nvim_buf_get_lines(0, 0, -1, false), "\n") .. "\n"
	end
	vim.system(cmd, { text = true, stdin = stdin, cwd = vim.fn.getcwd() }, function(r)
		if r.code ~= 0 then
			vim.schedule(function()
				vim.notify("slotr: " .. (r.stderr or ""), vim.log.levels.ERROR)
			end)
		end
	end)
end

vim.keymap.set("n", "<leader>Rr", function()
	run()
end, { desc = "slotr: pick task" })
vim.keymap.set("n", "<leader>Re", function()
	vim.cmd("edit " .. vim.fn.getcwd() .. "/slotr.toml")
end, { desc = "slotr: edit tasks" })
