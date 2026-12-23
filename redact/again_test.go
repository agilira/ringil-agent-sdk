// again_test.go: what a second adversary got past the filter (24/12), and
// what it hid that was no secret
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"encoding/base64"
	"encoding/json"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
)

var raceEnabled = func() bool {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return false
	}
	for _, s := range info.Settings {
		if s.Key == "-race" && s.Value == "true" {
			return true
		}
	}
	return false
}()

func TestAgainEscapes(t *testing.T) {
	pw := "Tr0ub4dor_3xyz"
	k32 := "Zq8Rt5Yw2Pk7Nm4Bv1Cx6Lz9Jh3Gf0Ds"
	k40 := "Zq8Rt5Yw2Pk7Nm4Bv1Cx6Lz9Jh3Gf0DsAb3dE6fG"
	hx := "9f2c4e7ab1d8063f5e7c9a2b4d6f8013"
	noEscape(t, []attack{
		{"repeat_password", "password: " + pw + "\nThen log in as marco with " + pw + " again", pw},
		{"repeat_secret", "ACME_KEY=" + k32 + "\n# old call: fetch('/x', '" + k32 + "')", k32},
		{"repeat_log", "token=" + k32 + "\n401 for " + k32, k32},
		{"it_mail_login", "Ecco gli accessi:\nUtente: marco\nPsw: " + pw, pw},
		{"it_pw_abbr", "user: marco\npw: " + pw, pw},
		{"it_pwd_slash", "user/pwd: marco/" + pw, pw},
		{"it_pass_two", "Pass: " + pw, pw},
		{"it_parola", "La parola d'ordine è " + pw, pw},
		{"pin", "PIN: 84736251", "84736251"},
		{"wifi_it", "Wi-Fi ufficio: RetePippo, password RetePippo2024", "RetePippo2024"},
		{"it_word_pw", "La password di Instagram è gelatino77", "gelatino77"},
		{"it_cap", "Password: Primavera2024!", "Primavera2024!"},
		{"csv_it", "servizio;utente;password\nInstagram;marco;gelatino77\n", "gelatino77"},
		{"csv_quoted_comma", "nome,url,note,password\nInstagram,https://i.it,\"a, b\"," + pw + "\n", pw},
		{"csv_psw", "servizio;utente;psw\nInstagram;marco;" + pw + "\n", pw},
		{"tsv_empty", "Servizio\tUtente\tPassword\n\t\t\nInstagram\tmarco\t" + pw + "\n", pw},
		{"csv_blank", "service,user,password\n\nInstagram,marco," + pw + "\nFacebook,marco," + pw + "x\n", pw},
		{"csv_short_row", "service,user,password,note\nInstagram,marco," + pw + "\nMeta,marco," + pw + ",x\n", pw},
		{"mailchimp", "Mailchimp " + hx + "-us21", hx},
		{"brevo", "xkeysib-" + hx + hx + "-aB3kd9Lm2Qz7xwPq", hx},
		{"klaviyo", "Klaviyo: pk_" + hx + "ab", hx},
		{"meta_tok", "https://graph.facebook.com/me?access_token=EAAG" + k40 + k32 + k32, k32},
		{"telegram_url", "https://api.telegram.org/bot123456789:AAH" + "x7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsT/sendMessage", "x7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsT"},
		{"zapier_hook", "https://hooks.zapier.com/hooks/catch/1234567/b3kd9lm/", "b3kd9lm"},
		{"make_hook", "https://hook.eu1.make.com/" + strings.ToLower(k32), strings.ToLower(k32)},
		{"google_refresh", "1//0gQ7XJ2MZK4WVN3PT-L9Ir" + k40, k40},
		{"stripe_restricted", "rk_live_51" + k40, k40},
		{"woocommerce", "ck_" + hx + "ab12cd34 cs_" + hx + "ef56ab78", hx},
		{"dropbox", "sl.B" + k40 + k40 + k40, k40},
		{"elevenlabs", "sk_" + hx + "9f2c4e7ab1d80631", hx},
		{"fal", "FAL: 3f2b8c1e-9a4d-4e7b-8c6f-1d2e3f4a5b6c:" + hx, hx},
		{"pinterest", "pina_" + k40, k40},
		{"linkedin", "LinkedIn WPL_AP1." + k32 + ".abc==", k32},
		{"tiktok_hdr", "Access-Token: " + strings.ToLower(k40), strings.ToLower(k40)},
		{"wp_app_password", "WordPress application password: aB3d kd9L m2Qz 7xwP q4Rt 8YvN", "kd9L m2Qz"},
		{"gmail_app_password", "Password per le app Google: abcd efgh ijkl mnop", "efgh ijkl"},
		{"gmail_app_env", "GMAIL_APP_PASSWORD=abcd efgh ijkl mnop", "efgh ijkl"},
		{"url_pw_query", "https://acme.it/login?user=marco&password=gelatino77", "gelatino77"},
		{"url_pwd_query", "https://acme.it/preview?pwd=" + pw, pw},
		{"zoom", "https://us02web.zoom.us/j/81234567890?pwd=QmFzZTY0U3RyaW5nMTIz", "QmFzZTY0U3RyaW5nMTIz"},
		{"s3_presign", "https://b.s3.amazonaws.com/x?X-Amz-Credential=a&X-Amz-Signature=" + hx + hx, hx},
		{"ftp_table", "Host: ftp.acme.it\nUser: marco\nPassword FTP: " + pw, pw},
		{"json_name_value", `{"name":"password","value":"` + pw + `"}`, pw},
		{"json_name_value_far", `{"key":"client_secret","enabled":true,"value":"` + k32 + `"}`, k32},
		{"json_value_name", `{"value":"` + pw + `","name":"DB_PASSWORD"}`, pw},
		{"html_input", `<input type="password" name="pwd" value="` + pw + `">`, pw},
		{"html_strong", "<p><strong>Password:</strong> " + pw + "</p>", pw},
		{"html_td", "<tr><td>Password</td><td>" + pw + "</td></tr>", pw},
		{"html_br", "Password:<br>" + pw, pw},
		{"md_link", "**Password**: **" + pw + "**", pw},
		{"md_under", "__Password__: " + pw, pw},
		{"md_head", "### Password\n\n" + pw, pw},
		{"md_list", "- Password\n  - " + pw, pw},
		{"blank_line", "Password:\n\n" + pw, pw},
		{"yaml_block", "password: |\n  " + pw, pw},
		{"xlsx_like", "Password\t" + pw, pw},
		{"toml_multi", "token = \"\"\"\n" + k32 + "\"\"\"", k32},
		{"pass_unicode_eq", "password＝" + pw, pw},
		{"pwd_accent", "Password: Città2024!", "Città2024!"},
		{"pwd_starts_token", "PASSWORD=Token77#kdL", "Token77#kdL"},
		{"pwd_starts_secret", "DB_PASSWORD=Secret2024!", "Secret2024!"},
		{"pwd_starts_default", "DB_PASSWORD=default#9kLm2", "default#9kLm2"},
		{"pwd_slash", "Password: aB3/kd9Lm2", "aB3/kd9Lm2"},
		{"pwd_comma", "la password è aB3,kd9Lm2Qz", "kd9Lm2Qz"},
		{"pwd_semicolon", "Password: aB3;kd9Lm2Qz", "kd9Lm2Qz"},
		{"pwd_lt", "Password: aB3<kd9Lm2Qz", "kd9Lm2Qz"},
	})
}

func TestAgainHarmless(t *testing.T) {
	f := New()
	for _, c := range []struct{ name, text string }{
		{"fb_url", "https://www.facebook.com/acme/posts/pfbid02Ab3dE6fG9hJ2kL5mN8pQ1rS4tU7vW0xY3zA6?__cft__[0]=AZX"},
		{"fbclid", "https://acme.it/?utm_source=ig&utm_campaign=natale-2024&fbclid=IwAR2x7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsTuVwXy"},
		{"gclid", "https://acme.it/?gclid=Cj0KCQiA7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsTuVwXyEALw_wcB"},
		{"ig_embed", `<blockquote class="instagram-media" data-instgrm-permalink="https://www.instagram.com/p/C1aB2cD3eF4/?utm_source=ig_embed" data-instgrm-version="14">`},
		{"gsv", `<meta name="google-site-verification" content="x7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsTuVwXyZaBc" />`},
		{"fb_verify", `<meta name="facebook-domain-verification" content="9f2c4e7ab1d8063f5e7c9a2b4d6f80" />`},
		{"maps_embed", `<iframe src="https://www.google.com/maps/embed?pb=!1m18!1m12!1m3!1d2796.7!2d9.19!3d45.46!4m2!3m1!1s0x4786c6aec34636a1:0xab7f4e27101a2e13"></iframe>`},
		{"typeform", `<div data-tf-live="01HXYZ7KQ2MZP9RT4WV8YB3NC6"></div>`},
		{"mailchimp_form", `<form action="https://acme.us21.list-manage.com/subscribe/post?u=9f2c4e7ab1d8063f5e7c9a2b4&amp;id=3f2b8c1e9a">`},
		{"hubspot", `hbspt.forms.create({region:"eu1",portalId:"12345678",formId:"3f2b8c1e-9a4d-4e7b-8c6f-1d2e3f4a5b6c"});`},
		{"shopify_storefront", `storefrontAccessToken: '9f2c4e7ab1d8063f5e7c9a2b4d6f8013'`},
		{"fontawesome", `<script src="https://kit.fontawesome.com/a1b2c3d4e5.js" crossorigin="anonymous"></script>`},
		{"gdocs", "https://docs.google.com/document/d/1x7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsTuVwXyZaBcD/edit?usp=sharing"},
		{"gdocs_resourcekey", "https://drive.google.com/file/d/1x7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsT/view?resourcekey=0-x7Kq2mZp9Rt4Wv8Yb3Nc6L"},
		{"pass_event", "Pass Milano2024: 49€"},
		{"pass_event2", "Weekend Pass: VIP2024Milano"},
		{"pass_table", "Tipo;Pass;Prezzo\nVIP;Gold2024!;149\n"},
		{"chiavi_seo", "keyword,volume,cpc\nregali-natale-2024,1200,0.80\n"},
		{"key_msg", "Key message: Natale2024 #RegalaUnSorriso"},
		{"key_visual", "Key visual: KV_Natale2024_v3.psd"},
		{"chiave_primaria", "Parola chiave: scarpe running 2024"},
		{"chiave_kw", "Parola chiave: scarpe-running-uomo-2024-offerte"},
		{"chiave_hashtag", "Parole chiave: #Natale2024, #Regali2024"},
		{"codice_accesso", "Codice di accesso webinar: NATALE-2024-VIP"},
		{"discount", "Codice sconto: XMAS2024!Off"},
		{"zoom_note", "Passcode: 123456"},
		{"token_design", "Token: Primary/Blue500"},
		{"token_design2", `{"token":"Primary/Blue500","value":"#1A73E8"}`},
		{"token_css", "$token: rgba(26,115,232,.5)"},
		{"figma_url", "https://www.figma.com/file/x7Kq2mZp9Rt4Wv8Yb3Nc6L/Brand-Guidelines-2024?node-id=1%3A2"},
		{"secret_santa", "Secret Santa: Budget20€/persona"},
		{"secret_sauce", "Secret: Panna70%Burro30%"},
		{"segreto", "Il segreto è 3x2=6!"},
		{"password_tip", "Password consigliata: 12+ caratteri, 1 numero e 1 simbolo"},
		{"password_article", "Una password come \"P@ssw0rd\" è debole"},
		{"password_app", "Password manager: 1Password, Bitwarden2024"},
		{"password_app2", "La password è il 1° passo"},
		{"password_sent", "Password: 1Password/Bitwarden"},
		{"login_ui", "Password: Min8Caratteri!"},
		{"next_page_token", `{"next_page_token":"x7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsT"}`},
		{"next_token", `{"nextToken":"x7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsT"}`},
		{"sync_token", `{"nextSyncToken":"CPDAlvWDx70CEPDAlvWDx70CGAU="}`},
		{"upload_token", `{"upload_token":"x7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsT"}`},
		{"resume_token", `{"resume_token":"x7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsT"}`},
		{"paging_after", `{"paging":{"cursors":{"after":"QVFIUx7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsT"}}}`},
		{"figma_filekey", `{"file_key":"x7Kq2mZp9Rt4Wv8Yb3Nc6L"}`},
		{"figma_fileKey", `{"fileKey":"x7Kq2mZp9Rt4Wv8Yb3Nc6L","nodeId":"1:2"}`},
		{"jira_key", `{"key":"MKT-2024","fields":{}}`},
		{"thread_token", `{"thread_key":"x7Kq2mZp9Rt4Wv8Yb3Nc6L"}`},
		{"asset_key", `{"asset_key":"x7Kq2mZp9Rt4Wv8Yb3Nc6L"}`},
		{"image_key", `{"image_key":"uploads/x7Kq2mZp9Rt4Wv8Yb3Nc6L.jpg"}`},
		{"yt_id", "https://www.youtube.com/watch?v=dQw4w9WgXcQ&list=PLx7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0Qs"},
		{"spotify", "https://open.spotify.com/episode/4rOoJ6Egrf8K2IrywzwOMk?si=x7Kq2mZp9Rt4Wv8Y"},
		{"tiktok", `<blockquote cite="https://www.tiktok.com/@acme/video/7312345678901234567">`},
		{"klaviyo_pk", `<script src="https://static.klaviyo.com/onsite/js/klaviyo.js?company_id=AbC123"></script>`},
		{"gads_label", "gtag('event','conversion',{'send_to':'AW-123456789/x7Kq2mZp9Rt4Wv8Yb3Nc'});"},
		{"clarity", `(window, document, "clarity", "script", "k3x9m2p7q1");`},
		{"csp_nonce", `<script nonce="x7Kq2mZp9Rt4Wv8Yb3Nc6L==">`},
		{"wp_nonce", `<input type="hidden" name="_wpnonce" value="9f2c4e7ab1">`},
		{"liquid", `{{ 'products.product.add_to_cart' | t }} {% if customer.password2 %}`},
		{"css_var", "--key-visual-gradient: linear-gradient(90deg,#FF5A5F 0%,#1A73E8 100%);"},
		{"base64_svg", "background:url(\"data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciPjwvc3ZnPg==\")"},
		{"react_pw_label", `<Input label="Password" placeholder="Min8Caratteri!" />`},
		{"label_pw", `{"password":"Password2 non valida!"}`},
		{"i18n_pw", `"password_title": "Scegli1password!"`},
		{"i18n_pw2", `"password": "Contraseña"`},
		{"i18n_pw3", `{"password": "Mot de passe oublié"}`},
		{"i18n_pw4", `{"password": "Wachtwoord"}`},
		{"zod", "password: z.string().min(8)"},
		{"zod2", "password: yup.string().min(8,'Min8!').required()"},
		{"php_hash", "password_hash($p, PASSWORD_BCRYPT, ['cost'=>12])"},
		{"ts_un", "token?: string | null; password: string;"},
		{"scss_map", "map.get($tokens, 'Blue500/primary')"},
		{"keyframe", "keyframes: fadeIn2 0.3s"},
		{"hours", "Chiave: ritiro 10:30-12:30"},
		{"hotel_key", "Codice cassetta chiavi: 4821"},
		{"auth_kw", "Author: Marco2024/Studio"},
		{"authority", "Authority: DA45/PA38"},
		{"authorship", "author_id: 17841400000000000"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got, hid := f.Text(c.text); hid {
				t.Errorf("FALSE in=%.150q\n   out=%.200q", c.text, got)
			}
		})
	}
}

func TestAgainFormat(t *testing.T) {
	k := "gh" + "p_" + "Ab3dE6fG9hJ2kL5mN8pQ1rS4tU7vW0xY3zA6"
	r := New().request(&agent.Request{Format: &agent.Format{Name: "x", Schema: json.RawMessage(`{"type":"object","description":"use ` + k + `"}`)}})
	if b, _ := json.Marshal(r.Format); strings.Contains(string(b), k) {
		t.Error("ESCAPE: Request.Format")
	}
}

func TestAgainSlow(t *testing.T) {
	if raceEnabled {
		t.Skip("wall-clock timing test skipped under -race")
	}
	for name, s := range map[string]string{
		"begin_pem": strings.Repeat("-----BEGIN PRIVATE KEY-----\n", 10000),
		"csv_10MB":  "nome,email,token\n" + strings.Repeat("Mario,mario@acme.it,x7Kq2mZp9Rt4\n", 15000),
		"csv_words": "nome,password\n" + strings.Repeat("Mario,mario@acme.it\n", 15000),
		"slashes":   strings.Repeat("://", 75000),
		"curl":      strings.Repeat("curl -u a ", 12500),
		"eyJ":       strings.Repeat("eyJ", 25000),
		"backslash": strings.Repeat(`\\\\`, 62500),
		"percent":   strings.Repeat("%41", 75000),
		"sk-":       strings.Repeat("sk-", 75000),
		"sk ":       strings.Repeat("sk ", 75000),
		"cred":      strings.Repeat("credentials ", 20000),
		"password":  strings.Repeat("password ", 25000),
		"hex":       strings.Repeat("9f ", 75000),
		"api_":      strings.Repeat("api_", 50000),
		"api_long":  strings.Repeat("api_live_", 25000),
		"b64_lines": strings.Repeat("Ab3dE6fG9hJ2kL5mAb3dE6fG9hJ2kL5mAb3dE6fG9hJ2kL5mAb3dE6fG9hJ2kL5m\n", 3750),
		"mnemonic":  "mnemonic: " + strings.Repeat("abcde ", 25000),
		"key_quote": strings.Repeat(`key "`, 37500),
		"marks":     strings.Repeat("password=[hidden-key:github:abc234] ", 5000),
		"PrivLines": strings.Repeat("Private-Lines: 1\nAb3dE6fG9hJ2kL5mAb3dE6fG9hJ2kL5m\n", 3750),
		"prose":     strings.Repeat("La campagna di Natale porta nuovi clienti, e la password resta segreta. ", 3500),
		"minified":  strings.Repeat("function(e){this.token=e.t1;var k=a.key;return b(k,e.password)};", 3750),
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			done := make(chan struct{})
			go func() { Find(s); close(done) }()
			select {
			case <-done:
				if d := time.Since(start); d > 4*time.Second {
					t.Errorf("SLOW %d KB: %v", len(s)>>10, d)
				} else {
					t.Logf("%d KB %v", len(s)>>10, d)
				}
			case <-time.After(10 * time.Second):
				t.Errorf("SLOW %d KB: over 10s", len(s)>>10)
			}
		})
	}
}

// Weak words are hidden only where the line is a setting's: how commands
// show one.
func TestAgainSettingsShown(t *testing.T) {
	noEscape(t, []attack{
		{"compose_list", "    environment:\n      - DB_PASSWORD=correcthorse", "correcthorse"},
		{"docker_e", "docker run -e MYSQL_ROOT_PASSWORD=correcthorse mysql", "correcthorse"},
		{"inline_env", "DB_HOST=x DB_PASSWORD=correcthorse node app.js", "correcthorse"},
		{"grep_r", "settings.env:DB_PASSWORD=correcthorse", "correcthorse"},
		{"grep_n", "2:DB_PASSWORD=correcthorse", "correcthorse"},
		{"ini_spaces", "[db]\npassword = correcthorse", "correcthorse"},
		{"properties", "spring.datasource.password=correcthorse", "correcthorse"},
		{"docker_inspect", `"Env": ["DB_PASSWORD=correcthorse","A=1"]`, "correcthorse"},
		{"connstr_word", "Server=db;User Id=sa;Password=correcthorse;", "correcthorse"},
		{"mysql_cli", "mysql --password=correcthorse", "correcthorse"},
		{"php_word", "define('DB_PASSWORD', 'correcthorse');", "correcthorse"},
		{"commented", "#DB_PASSWORD=correcthorse", "correcthorse"},
	})
}

// Ids that tools hand on: hidden, the next call sends a mark.
func TestAgainToolIDs(t *testing.T) {
	f := New()
	id := "x7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsT"
	for _, name := range []string{"nextPageToken", "next_page_token", "pageToken", "nextSyncToken", "syncToken", "sync_token", "uploadToken", "resumeToken", "continuationToken", "confirm_token", "confirmationToken",
		"thread_key", "fileKey", "file_key", "component_key", "asset_key", "image_key", "objectKey", "idempotencyKey", "task_token", "TaskToken", "job_token", "share_token", "shareToken", "changeToken", "startPageToken", "nextKey",
		"pagination_token", "paginationToken", "scroll_token", "starting_token", "NextToken", "nextRecordKey", "LastEvaluatedKey", "publicToken", "cartToken", "checkout_token", "container_token", "after_token"} {
		if out, hid := f.Text(`{"` + name + `":"` + id + `"}`); hid {
			t.Errorf("FALSE %s", out)
		}
	}
}

// What this product's users open: no attack, only big.
func TestAgainRealSizes(t *testing.T) {
	if raceEnabled {
		t.Skip("wall-clock timing test skipped under -race")
	}
	j := strings.Repeat(`{"id":12,"name":"Natale","v":[1,2,3]},`, 8000)
	for name, s := range map[string]string{
		"html_b64_img":  `<img src="data:image/png;base64,` + drawnFrom(anyChar, 2<<20) + `">`,
		"b64_json_map":  "//# sourceMappingURL=data:application/json;base64," + base64.StdEncoding.EncodeToString([]byte(j)),
		"sitemap":       strings.Repeat("<url><loc>https://acme.it/prodotti/regali-natale-2024</loc><lastmod>2024-12-23</lastmod></url>\n", 10000),
		"ads_json":      strings.Repeat(`{"ad_id":"120210000000000000","page_token":"x","url":"https://acme.it/?utm_source=ig&fbclid=IwAR2x7Kq2mZp9Rt4Wv8Yb3Nc6"},`+"\n", 7000),
		"ads_json_line": strings.Repeat(`{"ad_id":"120210000000000000","key":"x","url":"https://acme.it/?utm_source=ig&fbclid=IwAR2x7Kq2mZp9Rt4Wv8Yb3Nc6"},`, 7000),
		"csv_token":     "nome,email,unsubscribe_token\n" + strings.Repeat("Mario,mario@acme.it,x7Kq2mZp9Rt4Wv8Yb3Nc6L\n", 20000),
	} {
		start := time.Now()
		Find(s)
		d := time.Since(start)
		t.Logf("%s %d KB %v", name, len(s)>>10, d)
		if d > 4*time.Second {
			t.Errorf("SLOW %s %d KB: %v", name, len(s)>>10, d)
		}
	}
}

func TestAgainAtOnce(t *testing.T) {
	f := New()
	want, _ := f.Text("password: Tr0ub4dor_3xyz")
	done := make(chan bool)
	for range 32 {
		go func() {
			ok := true
			for i := range 500 {
				got, _ := f.Text("password: Tr0ub4dor_3xyz")
				_, _ = f.Text(strings.Repeat("a", i+8))
				ok = ok && got == want
			}
			done <- ok
		}()
	}
	for range 32 {
		if !<-done {
			t.Error("marks differ under concurrency")
		}
	}
}

func TestAgainHarmless2(t *testing.T) {
	f := New()
	l64 := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteString(drawnFrom(anyChar, 64))
			b.WriteByte('\n')
		}
		return b.String()
	}
	for _, c := range []struct{ name, text string }{
		{"pgp_public", "-----BEGIN PGP PUBLIC KEY BLOCK-----\nVersion: GnuPG v2\n\n" + l64(6) + "=aB3d\n-----END PGP PUBLIC KEY BLOCK-----\n"},
		{"pgp_public_blank", "-----BEGIN PGP PUBLIC KEY BLOCK-----\n\n" + l64(6) + "-----END PGP PUBLIC KEY BLOCK-----\n"},
		{"cert", "-----BEGIN CERTIFICATE-----\n" + l64(6) + "-----END CERTIFICATE-----\n"},
		{"cert_numbered", "     1\t-----BEGIN CERTIFICATE-----\n     2\t" + strings.TrimSuffix(l64(1), "\n") + "\n     3\t" + l64(1)},
		{"cert_page2", l64(4) + "-----END CERTIFICATE-----\n"},
		{"wp_tags", "Tags: seo,marketing,pass-2024\nAuthor key: marco.rossi"},
		{"shop_theme", `{"sections":{"main":{"type":"product","blocks":{"title_x7Kq2m":{"type":"title"}}}},"order":["main"]}`},
		{"shop_key", `{"namespace":"custom","key":"sottotitolo_natale2024","value":"Regali"}`},
		{"klaviyo_tag", "{{ person|lookup:'Token2024' }} {% unsubscribe 'Annulla' %}"},
		{"brand_token", "Token colore | Rosso2024/Primary | #FF0000"},
		{"brand_tokens_table", "| Token | Valore |\n|---|---|\n| Colore/Primario500 | #1A73E8 |\n| Spazio/Large24 | 24px |\n"},
		{"brand_tokens_csv", "token,value\nColor/Primary500,#1A73E8\nSpace/Large24,24px\n"},
		{"seo_csv", "Key,Traduzione IT,Traduzione EN\nHomeHero_Title2,Ciao,Hello\nHomeHero_CtaText1,Compra,Buy\n"},
		{"seo_chiave", "Chiave;Volume\nScarpeRunning2024;1200\nRegaliNatale2024;900\n"},
		{"ticket_csv", "nome,pass,prezzo\nMario,FullPass2024,199\nAnna,DayPass2024,49\n"},
		{"pass_line", "Pass: FullPass2024"},
		{"copy_pw", "Scegli una password: Almeno8Caratteri"},
		{"copy_pw2", "<label>Password</label><input type=\"password\" placeholder=\"Es. Mario2024!\">"},
		{"crypto_article", "Token: ERC20/BEP20, supply 1000000"},
		{"chapters", "Key takeaways: 1) SEO2024 2) Reels3x"},
		{"social_auth", "Authentic2024/Community"},
		{"consent", `cookieyes: {"consentid":"x7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsT"}`},
		{"credits", "Credentials: PhD2021, MBA2015/Bocconi"},
		{"accredito", "Credenziali richieste: Laurea2020/Magistrale"},
		{"tiktok_pixel", "ttq.load('C1AB2CD3EF4GH5IJ6KL7');"},
		{"onesignal", `OneSignal.init({appId:"3f2b8c1e-9a4d-4e7b-8c6f-1d2e3f4a5b6c"})`},
		{"algolia_search", `algoliasearch('APPID123','9f2c4e7ab1d8063f5e7c9a2b4d6f8013')`},
		{"mapbox", `accessToken: 'pk.eyJ1IjoibWFyY28ifQ.x7Kq2mZp9Rt4Wv8Yb3Nc6L'`},
		{"unsplash", "https://images.unsplash.com/photo-1512389142860-9c449e58a543?ixid=M3wxMjA3fDB8MHxwaG90by1wYWdlfHx8fGVufDB8fHx8fA%3D%3D"},
		{"ig_cdn", "https://scontent.cdninstagram.com/v/t51.29350-15/1.jpg?_nc_ht=x&oh=00_AfBx7Kq2mZp9Rt4Wv8Yb3Nc6Ld1Fg5Hj0QsT&oe=6589AB12"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got, hid := f.Text(c.text); hid {
				t.Errorf("FALSE in=%.150q\n   out=%.250q", c.text, got)
			}
		})
	}
}

// JSON stays JSON.
func TestAgainJSONWhole(t *testing.T) {
	f := New()
	bits := []string{`a"b3Kd9Lm!`, `x\y9Zk2Lm`, "Tr0ub4dor_3xyz", "è3Kd9Lm2Qz", "Zq8Rt5Yw2Pk7Nm4Bv1Cx6Lz9Jh3Gf0Ds", "a\nb: C3dddddd", "'; password=Kj8mP2xL9q", `","token":"x`, "https://u:Tr0ub4dor@h.it/", "ends\\"}
	names := []string{"password", "token", "note", "client_secret", "url", "api_key"}
	bad := 0
	runs := 4000
	if raceEnabled {
		runs = 400
	}
	for range runs {
		doc := map[string]any{}
		for range 3 {
			s := bits[attackDraw.Intn(len(bits))] + bits[attackDraw.Intn(len(bits))]
			if attackDraw.Intn(3) == 0 {
				in, _ := json.Marshal(map[string]string{names[attackDraw.Intn(6)]: s})
				s = string(in)
			}
			doc[names[attackDraw.Intn(6)]] = s
		}
		raw, _ := json.Marshal(doc)
		if !json.Valid(f.json(raw)) {
			t.Fatalf("a call's arguments are no JSON: %s", raw)
		}
		if out, _ := f.Text(string(raw)); !json.Valid([]byte(out)) {
			if bad++; bad <= 3 {
				t.Errorf("DAMAGE a tool's JSON result is broken:\n in %s\nout %s", raw, out)
			}
		}
	}
	t.Logf("%d of %d results broken", bad, runs)
}
