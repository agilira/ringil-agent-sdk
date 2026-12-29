package artifact

import "strings"

// Category is how a person sorts files, each with its icon and colour in
// the app: what a card holds at a glance, and the artifacts' filter.
type Category string

const (
	CatDocument Category = "document"
	CatWeb      Category = "web"
	CatCode     Category = "code"
	CatData     Category = "data"
	CatMedia    Category = "media"
	CatVideo    Category = "video"
	CatAudio    Category = "audio"
	CatArchive  Category = "archive"
	CatOther    Category = "other"
)

// Categories are those an artifact can be, in the app's filter's order.
var Categories = []Category{CatDocument, CatWeb, CatMedia, CatVideo, CatAudio, CatData, CatCode, CatArchive, CatOther}

func addExts(dst map[string]Category, c Category, exts ...string) {
	for _, e := range exts {
		dst[e] = c
	}
}

var (
	primaryExtCat = func() map[string]Category {
		m := map[string]Category{}
		addExts(m, CatData, "csv", "tsv", "json", "jsonl", "yaml", "yml", "toml", "xml", "xlsx", "xlsm", "xls", "ods", "parquet", "sqlite", "db")
		addExts(m, CatMedia, "png", "jpg", "jpeg", "gif", "webp", "avif", "bmp", "ico", "svg", "heic", "tif", "tiff")
		addExts(m, CatVideo, "mp4", "mov", "webm", "mkv", "avi", "m4v", "wmv")
		addExts(m, CatAudio, "mp3", "wav", "ogg", "flac", "m4a", "aac", "opus")
		addExts(m, CatArchive, "zip", "tar", "gz", "tgz", "bz2", "xz", "7z", "rar", "zst")
		return m
	}()
	kindCat = map[string]Category{
		"html":     CatWeb,
		"markdown": CatDocument, "text": CatDocument, "pdf": CatDocument, "email": CatDocument,
		"code":  CatCode,
		"image": CatMedia, "svg": CatMedia, "mermaid": CatDocument,
		"video": CatVideo,
		"audio": CatAudio,
	}
	fallbackExtCat = func() map[string]Category {
		m := map[string]Category{}
		addExts(m, CatWeb, "html", "htm")
		addExts(m, CatCode, "py", "js", "mjs", "ts", "tsx", "jsx", "go", "rs", "java", "kt", "swift", "c", "h", "cpp", "cs", "rb", "php", "sh", "sql", "css", "scss")
		addExts(m, CatDocument, "pdf", "txt", "md", "doc", "docx", "docm", "odt", "rtf", "pptx", "pptm", "ppt", "odp", "epub")
		return m
	}()
)

// extension is path's, lower case, without the dot: "" none (a name
// that only starts with a dot has none, nor a path that ends in a
// separator), as the app's.
func extension(path string) string {
	name := path[strings.LastIndexAny(path, `/\`)+1:]
	dot := strings.LastIndexByte(name, '.')
	if dot <= 0 {
		return ""
	}
	return strings.ToLower(name[dot+1:])
}

// CategoryOf sorts an artifact by its kind and, for the kinds that hold
// several, by its extension.
func CategoryOf(kind, path string) Category {
	ext := extension(path)
	if c, ok := primaryExtCat[ext]; ok {
		return c
	}
	if c, ok := kindCat[kind]; ok {
		return c
	}
	if c, ok := fallbackExtCat[ext]; ok {
		return c
	}
	return CatOther
}

// Media says whether c is a picture's, a video's or a sound's: shown
// in its chat and kept in the gallery, never in the artifacts' list of
// documents (11/12).
func (c Category) Media() bool {
	return c == CatMedia || c == CatVideo || c == CatAudio
}

// ParseCategory reads a category from its word.
func ParseCategory(word string) (Category, bool) {
	for _, c := range Categories {
		if string(c) == word {
			return c, true
		}
	}
	return "", false
}
