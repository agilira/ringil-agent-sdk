// works.go: who does each kind of work, a tool of ours or the terminal
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"slices"
	"strings"
)

// work is a kind of work: done by tools of ours, or, where there is none yet,
// a job for the terminal, which is the last resort (Antonio, 31/12: with it at
// hand a model did everything there, reading files too). When a tool of ours
// comes, its work gets the tool in place of the job, and the terminal is no
// more opened for it. Git and programs to build are no job: this is no tool for
// developers, and the terminal opens for them when the user speaks of them
// (terminalasked.go).
type work struct {
	does  string
	tools []string
	job   string     // its name for use_terminal; "" where tools do it
	needs string     // what is said of the job to the model
	shows []fileKind // the files commands are given for it
	// free: on the computer itself, commands run outside the sandbox alone;
	// outside: they may, for a program the sandbox stops.
	free, outside bool
	// python: done in Ringil's own Python (benchpython.go), the same
	// on every system, where it can be had; else with commands.
	python bool
}

// workTable is the table: every tool the agent may have is in it (a test says so).
var workTable = []work{
	{does: "list, search and read files", tools: []string{"list_directory", "glob", "grep", "read_file", "read_document"}},
	{does: "make folders, move, rename, copy, zip, unzip, put in the trash", tools: []string{organizeTool}},
	{does: "write and correct texts, web pages, code", tools: []string{"write_file", "edit_file", tryPageTool, pickFontsTool}},
	{does: "PDFs", tools: []string{"edit_pdf"}},
	{does: "workbooks", tools: []string{"write_sheet", "edit_sheet"}},
	{does: "resize, crop, turn, convert images, take them out of a PDF", tools: []string{editImagesTool}},
	{does: "make images, look at images, audio and video", tools: []string{generateImageTool, viewMediaTool}},
	{does: "search and read the web", tools: []string{"web_search"}},
	{does: "simple sums, date and time", tools: []string{"calculate", "now"}},
	{does: "works, projects, what the app shows", tools: []string{startWorkTool, createProjectTool, startProject, useAppTool, detailsTool, "add_artifact", "list_artifacts"}},
	{does: "memory, notes, plans", tools: []string{"remember", "recall", "forget", "import_memory", "notes", planTool, "todo_write", "read_history"}},
	{does: "automations, workflows, checks", tools: []string{"create_trigger", "delete_trigger", "list_triggers", "run_workflow", "save_workflow", "run_saved_workflow", "check_later", "stop_checking", budgetTool}},
	{does: "skills, servers, workers, tools", tools: []string{"load_skill", "read_skill_file", "run_skill_script", "create_skill", installSkillTool, addServerTool, "explore", "general", "tool_search"}},
	{does: "the terminal itself", tools: []string{openTerminalTool, runPythonTool, "bash", "bash_output", "bash_kill"}},

	{does: "work out many data", job: "data", needs: "sums, groups, comparisons on the rows of CSV or Excel files",
		shows: []fileKind{kindData, kindBook, kindText}, python: true},
	{does: "make or change Word files and presentations, convert documents", job: "office", needs: "make or change a Word file or a presentation, turn Word, Excel and PowerPoint files into PDF. LibreOffice (soffice) runs only with unsandboxed",
		shows: []fileKind{kindWord, kindSlides, kindBook, kindImage, kindData, kindText}, outside: true, python: true},
	{does: "cut or convert audio and video", job: "media", needs: "cut, join or convert audio and video; put a logo on photos, collages, black and white, pictures edit_images cannot open",
		shows: []fileKind{kindMedia, kindImage, kindText}},
	{does: "archives but zip", job: "archives", needs: "open an archive that is not a zip (rar, 7z, tar), or a zip whose password the user gave",
		shows: []fileKind{kindArchive}},
	{does: "the computer itself", job: "computer", needs: "anything on the computer itself: why it is slow or what does not work, repair it, clear caches and free space, install, update or remove programs",
		free: true},
	{does: "what the user wants done with a program", job: askedJob, needs: "the user themselves asked for the terminal, a program or a script, git, or an app to be built or run: give their words in said"},
}

// kindTools say which tools work on a kind of file.
var kindTools = map[fileKind]string{
	kindPDF:     "read_document reads a PDF, edit_pdf changes it (pages, texts, pictures, forms, weight), view_media shows its pages, edit_images takes its pictures and its pages out as images",
	kindBook:    "read_document reads a workbook, edit_sheet changes it, write_sheet makes one",
	kindWord:    "read_document reads a Word file",
	kindSlides:  "read_document reads a presentation",
	kindImage:   "edit_images resizes, crops, turns, lightens and converts images, view_media shows one",
	kindMedia:   "view_media shows a video or plays a sound",
	kindPage:    "read_file reads a web page, edit_file and write_file change it",
	kindArchive: "organize_files opens and makes zip archives",
	kindData:    "read_file reads it, grep searches in it",
	kindText:    "read_file reads it, edit_file and write_file change it",
}

// askedJob is the user's own request for the terminal.
const askedJob = "asked"

// jobNamed is the work of that job; nil for none.
func jobNamed(name string) *work {
	i := slices.IndexFunc(workTable, func(w work) bool { return w.job != "" && w.job == name })
	if i < 0 {
		return nil
	}
	return &workTable[i]
}

// jobsSaid are the names of the jobs, and what each is.
func jobsSaid() (names, said string) {
	var list, lines []string
	for _, w := range workTable {
		if w.job != "" {
			list, lines = append(list, w.job), append(lines, w.job+": "+w.needs)
		}
	}
	return strings.Join(list, ","), strings.Join(lines, "; ")
}
