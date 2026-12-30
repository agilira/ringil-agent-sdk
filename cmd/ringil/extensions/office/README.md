# office-viewer: Word, Excel and PowerPoint files shown in the browser
### an AGILira library

office-viewer shows `.docx`, `.xlsx` and `.pptx` files on a Canvas, in the browser: no Office, no server, nothing sent anywhere. It reads and never writes. It is the viewer of Ringil, which shows files of people it does not know, on their own computer.

It began as [office-open-xml-viewer](https://github.com/yukiyokotani/office-open-xml-viewer) 0.92.0 by Yuki Yokotani (silurus), published as `@silurus/ooxml`, whose work it keeps whole: the parsers in Rust and WebAssembly, the renderers in TypeScript, the API. The packages keep its names, so that its news can still be taken in. office-viewer is not affiliated with it, nor endorsed by its author. For anything but Ringil, the original is the one to use.

## Project scope: read-only viewing

It shows files, and lets text be selected and searched. Changing and saving them is out of scope, as it is for the original.

## What differs

- **Limits.** More of what a file can ask for is bounded, so that one made to take all the time or memory is an error: long paragraphs, tables, SVG pictures, text of a sheet
- **Excel.** The column headings are taller and the row numbers are centred
- **The build.** One archive with the browser library and its licences, the same bytes each time
- Upstream's workflows are not run here, and nothing is published to npm

Release by release: [changelog](https://github.com/agilira/office-viewer/blob/v0.1.2/changelog/). What came before is in upstream's [CHANGELOG.md](https://github.com/agilira/office-viewer/blob/v0.1.2/CHANGELOG.md).

## Security & Privacy

A file is not to be trusted. It runs no script, and what it asks for is bounded: the size it unzips to, cells, pages, pictures, and the work of laying it out. A file past a bound is an error.

- A bound is no sandbox. Show files you do not know in a page of their own, of no origin and no network, and close it when it does not answer
- `mode: "worker"` keeps the page answering while a file is read. SVG pictures are always drawn by the page itself, and one made for it can still keep it busy
- The names of a file's fonts are asked of the font source you set, if you set one
- `resourceLimits` and `internalLimitScale` change the bounds; the ones they have are for people's own computers

To report a vulnerability: [SECURITY.md](https://github.com/agilira/office-viewer/blob/v0.1.2/SECURITY.md).

## License

[MIT](https://github.com/agilira/office-viewer/blob/v0.1.2/LICENSE), as the original: copyright of Yuki Yokotani for what comes from it, of AGILira for the rest. What it is made with: [THIRD_PARTY_NOTICES.md](https://github.com/agilira/office-viewer/blob/v0.1.2/THIRD_PARTY_NOTICES.md).
