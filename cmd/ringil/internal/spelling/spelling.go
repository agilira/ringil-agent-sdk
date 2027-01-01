// spelling.go: the spell checker's languages, where the system has no
// say in them (Linux: WebKitGTK checks with the dictionaries Enchant
// finds, the ones the distribution's packages put there). The window's
// side is menu_linux.go; this is what does not need it.
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

// Package spelling is the spell checker of the app's window: its languages,
// its menu and its dictionaries.
package spelling

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// dictSource: LibreOffice's dictionaries (Hunspell's, the ones the
// distributions ship), at a commit: what is fetched does not change
// under the app.
const dictSource = "https://raw.githubusercontent.com/LibreOffice/dictionaries/79195b017e6d70151337856c59e7d13d311d6630/"

// spellLang: a language one can pick, its dictionary's path in
// dictSource ("" only the system's), its name in English and Italian.
type spellLang struct{ code, path, en, it string }

var spellLangs = []spellLang{
	{"af_ZA", "af_ZA/af_ZA", "Afrikaans", "afrikaans"},
	{"sq_AL", "sq_AL/sq_AL", "Albanian", "albanese"},
	{"ar", "ar/ar", "Arabic", "arabo"},
	{"bn_BD", "bn_BD/bn_BD", "Bengali", "bengalese"},
	{"bs_BA", "bs_BA/bs_BA", "Bosnian", "bosniaco"},
	{"bg_BG", "bg_BG/bg_BG", "Bulgarian", "bulgaro"},
	{"ca", "ca/dictionaries/ca", "Catalan", "catalano"},
	{"cs_CZ", "cs_CZ/cs_CZ", "Czech", "ceco"},
	{"hr_HR", "hr_HR/hr_HR", "Croatian", "croato"},
	{"da_DK", "da_DK/da_DK", "Danish", "danese"},
	{"nl_NL", "nl_NL/nl_NL", "Dutch", "olandese"},
	{"en_AU", "en/en_AU", "English (Australia)", "inglese (Australia)"},
	{"en_CA", "en/en_CA", "English (Canada)", "inglese (Canada)"},
	{"en_GB", "en/en_GB", "English (United Kingdom)", "inglese (Regno Unito)"},
	{"en_US", "en/en_US", "English (United States)", "inglese (Stati Uniti)"},
	{"eo", "eo/eo", "Esperanto", "esperanto"},
	{"et_EE", "et_EE/et_EE", "Estonian", "estone"},
	{"fa_IR", "fa_IR/fa-IR", "Persian", "persiano"},
	{"fr_FR", "fr_FR/dictionaries/fr", "French", "francese"},
	{"gl_ES", "gl/gl_ES", "Galician", "galiziano"},
	{"de_AT", "de/de_AT_frami", "German (Austria)", "tedesco (Austria)"},
	{"de_DE", "de/de_DE_frami", "German (Germany)", "tedesco (Germania)"},
	{"de_CH", "de/de_CH_frami", "German (Switzerland)", "tedesco (Svizzera)"},
	{"el_GR", "el_GR/el_GR", "Greek", "greco"},
	{"he_IL", "he_IL/he_IL", "Hebrew", "ebraico"},
	{"hi_IN", "hi_IN/hi_IN", "Hindi", "hindi"},
	{"hu_HU", "hu_HU/hu_HU", "Hungarian", "ungherese"},
	{"is", "is/is", "Icelandic", "islandese"},
	{"id_ID", "id/id_ID", "Indonesian", "indonesiano"},
	{"it_IT", "it_IT/it_IT", "Italian", "italiano"},
	{"it_CH", "", "Italian (Switzerland)", "italiano (Svizzera)"},
	{"ko_KR", "ko_KR/ko_KR", "Korean", "coreano"},
	{"lv_LV", "lv_LV/lv_LV", "Latvian", "lettone"},
	{"lt_LT", "lt_LT/lt", "Lithuanian", "lituano"},
	{"nb_NO", "no/nb_NO", "Norwegian (Bokmål)", "norvegese (bokmål)"},
	{"nn_NO", "no/nn_NO", "Norwegian (Nynorsk)", "norvegese (nynorsk)"},
	{"pl_PL", "pl_PL/pl_PL", "Polish", "polacco"},
	{"pt_BR", "pt_BR/pt_BR", "Portuguese (Brazil)", "portoghese (Brasile)"},
	{"pt_PT", "pt_PT/pt_PT", "Portuguese (Portugal)", "portoghese (Portogallo)"},
	{"ro_RO", "ro/ro_RO", "Romanian", "rumeno"},
	{"ru_RU", "ru_RU/ru_RU", "Russian", "russo"},
	{"sr", "sr/sr", "Serbian", "serbo"},
	{"sk_SK", "sk_SK/sk_SK", "Slovak", "slovacco"},
	{"sl_SI", "sl_SI/sl_SI", "Slovenian", "sloveno"},
	{"es_MX", "es/es_MX", "Spanish (Mexico)", "spagnolo (Messico)"},
	{"es_ES", "es/es_ES", "Spanish (Spain)", "spagnolo (Spagna)"},
	{"sv_SE", "sv_SE/dictionaries/sv_SE", "Swedish", "svedese"},
	{"ta_IN", "ta_IN/ta_IN", "Tamil", "tamil"},
	{"tr_TR", "tr_TR/tr_TR", "Turkish", "turco"},
	{"uk_UA", "uk_UA/uk_UA", "Ukrainian", "ucraino"},
	{"vi_VN", "vi/vi_VN", "Vietnamese", "vietnamita"},
}

// spellLangOf: a language of the table by its code.
func spellLangOf(code string) (spellLang, bool) {
	for _, l := range spellLangs {
		if l.code == code {
			return l, true
		}
	}
	return spellLang{}, false
}

// spellDirs: where Enchant finds Hunspell's dictionaries, the user's own
// last (the fetched ones go there); configDir is the user's.
func spellDirs(configDir string) []string {
	dirs := []string{"/usr/share/hunspell", "/usr/share/myspell"}
	if configDir != "" {
		dirs = append(dirs, filepath.Join(configDir, "enchant", "hunspell"))
	}
	return dirs
}

// spellInstalled: a language has its dictionary in one of dirs.
func spellInstalled(code string, dirs []string) bool {
	for _, dir := range dirs {
		if _, err := os.Stat(filepath.Join(dir, code+".dic")); err == nil {
			return true
		}
	}
	return false
}

// spellAuto: the automatic dictionaries, the one of the language the
// person writes in first (its suggestions lead), the app's language's
// after it; each "" without one. The page names a language by two
// letters (it, en).
func spellAuto(app, written string, installed func(string) bool) (first, second string) {
	dict := func(lang string) string {
		for _, code := range map[string][]string{"it": {"it_IT"}, "en": {"en_US", "en_GB"}}[lang] {
			if installed(code) {
				return code
			}
		}
		return ""
	}
	first, second = dict(written), dict(app)
	if first == "" || first == second {
		first, second = second, ""
	}
	return first, second
}

// fetchDict puts a language's two files (.aff, .dic) from source in dir,
// under its code: both or neither, each written aside and then put in
// place, the .dic last (Enchant lists a language by its .dic).
func fetchDict(ctx context.Context, source string, l spellLang, dir string) error {
	if l.path == "" {
		return fmt.Errorf("%s: only the system's", l.code)
	}
	got := map[string][]byte{}
	for _, ext := range []string{".aff", ".dic"} {
		b, err := fetchFile(ctx, source+l.path+ext)
		if err != nil {
			return err
		}
		got[ext] = b
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	for _, ext := range []string{".aff", ".dic"} {
		tmp := filepath.Join(dir, "."+l.code+ext+".part")
		if err := os.WriteFile(tmp, got[ext], 0o600); err != nil {
			_ = os.Remove(tmp)
			return err
		}
		if err := os.Rename(tmp, filepath.Join(dir, l.code+ext)); err != nil {
			_ = os.Remove(tmp)
			return err
		}
	}
	return nil
}

// dictLimit: no dictionary is larger (the largest, Turkish's, is 36 MB).
var dictLimit = 64 << 20

// fetchFile: one file, at most dictLimit, in a minute.
func fetchFile(ctx context.Context, url string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, int64(dictLimit)+1))
	if err != nil {
		return nil, err
	}
	if len(b) > dictLimit {
		return nil, fmt.Errorf("%s: larger than %d bytes", url, dictLimit)
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return nil, fmt.Errorf("%s: empty", url)
	}
	return b, nil
}
