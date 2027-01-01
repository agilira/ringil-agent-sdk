// attack_test.go: what an adversary got past the filter once (23/12), each
// closed since, and what it hid that was no secret
//
// Copyright (c) 2026 AGILira - A. Giordano
// SPDX-License-Identifier: MPL-2.0

package redact

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	agent "github.com/agilira/ringil-agent-sdk"
)

var attackDraw = rand.New(rand.NewSource(7))

const anyChar = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
const hexChar = "0123456789abcdef"

func drawnFrom(a string, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = a[attackDraw.Intn(len(a))]
	}
	return string(b)
}

type attack struct{ name, text, secret string }

func noEscape(t *testing.T, list []attack) {
	f := New()
	for _, c := range list {
		t.Run(c.name, func(t *testing.T) {
			got, _ := f.Text(c.text)
			// any 12 consecutive characters of the secret left are a leak
			n := min(len(c.secret), 12)
			for i := 0; i+n <= len(c.secret); i++ {
				if strings.Contains(got, c.secret[i:i+n]) {
					t.Errorf("ESCAPE in=%.160q\n   out=%.200q", c.text, got)
					return
				}
			}
		})
	}
}

func TestAttackFormats(t *testing.T) {
	k40 := drawnFrom(anyChar+"/+", 40)
	k32 := drawnFrom(anyChar, 32)
	h32 := drawnFrom(hexChar, 32)
	h40 := drawnFrom(hexChar, 40)
	gh := "gh" + "p_" + drawnFrom(anyChar, 36)
	ant := "sk-" + "ant-api03-" + drawnFrom(anyChar+"_-", 93) + "AA"
	oai := "sk-" + "proj-" + drawnFrom(anyChar, 74) + "T3Blbk" + "FJ" + drawnFrom(anyChar, 74)
	auth := base64.StdEncoding.EncodeToString([]byte("marco:Sup3rS3gr3ta!pw"))
	pw := "Tr0ub4dor&3xyz"
	pem := drawnFrom(anyChar+"+/", 64) + "\n" + drawnFrom(anyChar+"+/", 64) + "\n" + drawnFrom(anyChar+"+/", 40) + "=="
	uu := drawnFrom(hexChar, 8) + "-" + drawnFrom(hexChar, 4) + "-4" + drawnFrom(hexChar, 3) + "-a" + drawnFrom(hexChar, 3) + "-" + drawnFrom(hexChar, 12)
	js := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	noEscape(t, []attack{
		{"aws_secret_creds", "[default]\naws_access_key_id = AKIA" + drawnFrom("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", 16) + "\naws_secret_access_key = " + k40, k40},
		{"aws_secret_json", `{"SecretAccessKey": "` + k40 + `", "SessionToken": "x"}`, k40},
		{"aws_secret_csv", "Access key ID,Secret access key\nAKIA" + drawnFrom("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", 16) + "," + k40, k40},
		{"aws_configure_prompt", "AWS Secret Access Key [None]: " + k40, k40},
		{"docker_auths", `{"auths":{"https://index.docker.io/v1/":{"auth":"` + auth + `"}}}`, auth},
		{"npmrc_authtoken", "//registry.example.org/:_authToken=" + uu, uu},
		{"npmrc_auth", "_auth=" + auth, auth},
		{"npmrc_password", "//reg.acme.it/:_password=" + auth, auth},
		{"netrc", "machine api.acme.it login marco password " + pw, pw},
		{"netrc_multi", "machine api.acme.it\n  login marco\n  password " + pw + "\n", pw},
		{"pgpass", "db.acme.it:5432:shop:marco:" + pw, pw},
		{"kube_token", "users:\n- name: a\n  user:\n    token: " + k32, k32},
		{"kube_client_key_data", "    client-key-data: " + base64.StdEncoding.EncodeToString([]byte("-----BEGIN RSA PRIVATE KEY-----\n"+pem+"\n-----END RSA PRIVATE KEY-----\n")), base64.StdEncoding.EncodeToString([]byte(pem))[8:40]},
		{"k8s_secret_b64", "kind: Secret\ndata:\n  db-pass: " + base64.StdEncoding.EncodeToString([]byte(pw)), base64.StdEncoding.EncodeToString([]byte(pw))},
		{"env_password_words", "DB_PASSWORD=correcthorse", "correcthorse"},
		{"env_password_quoted_short", `password = "segreta"`, "segreta"},
		{"json_password_word", `{"password": "correcthorse"}`, "correcthorse"},
		{"yaml_password_quoted_word", `password: "correcthorsebattery"`, "correcthorsebattery"},
		{"password_with_symbols", "DB_PASSWORD=aB3(kd9;Lm2,Qz7", "kd9;Lm2,Qz7"},
		{"password_camel_digit", "PASSWORD=Giovanni1", "Giovanni1"},
		{"password_lowcamel", "PASSWORD=marcoRossi7", "marcoRossi7"},
		{"password_digits", "PASSWORD=84736251", "84736251"},
		{"password_upper", "PASSWORD=GATTO_NERO77", "GATTO_NERO77"},
		{"password_dotted", "PASSWORD=marco.rossi77", "marco.rossi77"},
		{"password_with_lt", "PASSWORD=aB3<kd9Lm2Qz7", "kd9Lm2Qz7"},
		{"password_with_example_word", "DB_PASSWORD=youRs9$kLm2Qz", "youRs9$kLm2Qz"},
		{"password_dollar_start", "DB_PASSWORD=$kd9Lm2Qz7!", "$kd9Lm2Qz7!"},
		{"password_xml", "<password>" + pw + "</password>", pw},
		{"password_xml_attr", `<add key="DbPassword" value="` + pw + `"/>`, pw},
		{"xml_add_secret", `<add key="ApiSecret" value="` + k32 + `"/>`, k32},
		{"maven_settings", "<server><username>m</username><password>" + pw + "</password></server>", pw},
		{"connstr_mssql", "Server=db;User Id=sa;Password=" + pw + ";", pw},
		{"connstr_pwd_short", "Server=db;Uid=sa;Pwd=ab12x;", "ab12x"},
		{"dsn_mysql_go", "marco:" + pw + "@tcp(db:3306)/shop", pw},
		{"url_at_in_pw", "postgres://marco:P@ss9w0rdLong@db.acme.it/shop", "ss9w0rdLong"},
		{"url_slash_in_pw", "postgres://marco:aB3/kd9Lm2Qz7x@db.acme.it/shop", "kd9Lm2Qz7x"},
		{"redis_url", "redis://:" + k32 + "@cache:6379/0", k32},
		{"git_remote_token_user", "https://" + drawnFrom(alnum, 20) + h40 + "@git.acme.it/a.git", h40},
		{"git_remote_hex", "origin https://" + h40 + "@git.acme.it/a.git (fetch)", h40},
		{"curl_u", "curl -u marco:" + pw + " https://api.acme.it", pw},
		{"mysql_p", "mysql -u root -p" + pw + " shop", pw},
		{"sshpass", "sshpass -p '" + pw + "' ssh root@h", pw},
		{"cli_password_space", "tool --password " + pw + " run", pw},
		{"cli_token_space", "tool --token " + k32, k32},
		{"header_x_api_key", "X-Api-Key: " + h32, h32},
		{"header_auth_token", "Authorization: Token " + h40, h40},
		{"header_auth_raw", "Authorization: " + h40, h40},
		{"header_basic_json", `{"Authorization":"Basic ` + auth + `"}`, auth},
		{"header_basic_curl", `curl -H 'Authorization: Basic ` + auth + `'`, auth},
		{"header_basic_js", "const h = `Basic " + auth + "`", auth},
		{"bearer_uuid", "Authorization: Bearer " + uu, uu},
		{"bearer_short", "Authorization: Bearer aB3kd9Lm2Qz7xw", "aB3kd9Lm2Qz7xw"},
		{"cookie_session", "Cookie: sessionid=" + k32 + "; a=b", k32},
		{"cookie_php", "Set-Cookie: PHPSESSID=" + h32 + "; path=/", h32},
		{"url_query_key", "https://maps.acme.it/x?key=" + k32, k32},
		{"url_query_access_token", "https://x.it/a?access_token=" + k32 + "&b=1", k32},
		{"json_escaped_github", `{"x":"` + strings.ReplaceAll(gh, "_", `\u005f`) + `"}`, gh[6:]},
		{"json_u002d_ant", strings.ReplaceAll(ant, "-", `\u002d`), ant[20:60]},
		{"json_nested_pw", js(js(`{"password":"` + pw + `"}`)), pw},
		{"json_nested_secret", js(`{"client_secret":"` + k32 + `"}`), k32},
		{"json_nested2_secret", js(js(js(`{"client_secret":"` + k32 + `"}`))), k32},
		{"html_ent", strings.ReplaceAll(ant, "-", "&#45;"), ant[20:60]},
		{"html_quot", `data-c="{&quot;client_secret&quot;:&quot;` + k32 + `&quot;}"`, k32},
		{"utf16_nul", string(utf16Of(gh)), string(utf16Of(gh))[20:50]},
		{"utf16_named", string(utf16Of("DB_PASSWORD=" + pw)), string(utf16Of(pw))},
		{"fullwidth", fullWidth(gh), fullWidth(gh)[12:60]},
		{"trunc_ant", "k=" + ant[:28], ant[14:28]},
		{"trunc_github", gh[:28], gh[4:28]},
		{"trunc_google", "AIza" + k32[:30], k32[:30]},
		{"trunc_aws", "AKIA" + "Q7XJ2MZK4WVN3PT", "Q7XJ2MZK4WVN3PT"},
		{"trunc_jwt", "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6Ik1hcmNvIn0", "eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6Ik1hcmNvIn0"},
		{"pem_tail_only", pem[65:] + "\n-----END RSA PRIVATE KEY-----", pem[65:129]},
		{"pem_encrypted_hdr", "-----BEGIN RSA PRIVATE KEY-----\nProc-Type: 4,ENCRYPTED\nDEK-Info: AES-128-CBC," + strings.ToUpper(h32) + "\n\n" + pem, pem[:64]},
		{"pem_diff", "+-----BEGIN PRIVATE KEY-----\n+" + strings.ReplaceAll(pem, "\n", "\n+") + "\n+-----END PRIVATE KEY-----", pem[:64]},
		{"pem_grep", "id:1:-----BEGIN PRIVATE KEY-----\nid:2:" + strings.ReplaceAll(pem, "\n", "\nid:3:") + "\nid:4:-----END PRIVATE KEY-----", pem[:64]},
		{"pem_grep_cut", "id_rsa-1-----BEGIN PRIVATE KEY-----\nid_rsa:2:" + strings.ReplaceAll(pem, "\n", "\nid_rsa:3:"), pem[:64]},
		{"pgp", "-----BEGIN PGP PRIVATE KEY BLOCK-----\nVersion: GnuPG v2\n\n" + pem, pem[:64]},
		{"putty", "PuTTY-User-Key-File-3: ssh-ed25519\nEncryption: none\nPrivate-Lines: 1\n" + pem[:64], pem[:64]},
		{"wireguard", "[Interface]\nPrivateKey = " + k40 + "abc=", k40},
		{"wireguard_psk", "PresharedKey = " + k40 + "abc=", k40},
		{"openai_nl", oai[:60] + "\n" + oai[60:], oai[70:150]},
		{"gitlab_nl", "glpat-" + k32[:10] + "\n" + k32[10:20], k32[:20]},
		{"csv_named", "service,token\nacme," + k32, k32},
		{"md_table_named", "| Service | Password |\n|---|---|\n| Acme | " + pw + " |", pw},
		{"md_table_row", "| Password | " + pw + " |", pw},
		{"md_bold", "**Password:** " + pw, pw},
		{"md_code", "Password: `" + pw + "`", pw},
		{"next_line", "Password:\n" + pw, pw},
		{"next_line_secret", "Client secret:\n  " + k32, k32},
		{"it_sentence", "la password del server è " + pw, pw},
		{"it_sentence2", "ti mando la password: " + pw, pw},
		{"it_usa", "usa la password " + pw + " per entrare", pw},
		{"it_chiave", "la chiave API di Acme è " + k32, k32},
		{"it_credenziali", "credenziali: marco " + pw, pw},
		{"es", "la contraseña es " + pw, pw},
		{"es_clave", "la clave es " + pw, pw},
		{"fr", "le mot de passe est " + pw, pw},
		{"fr_clef", "la clé API est " + k32, k32},
		{"de", "das Passwort ist " + pw, pw},
		{"de_kennwort", "Kennwort: " + pw, pw},
		{"pt_senha", "senha: " + pw, pw},
		{"tf", "variable \"db_password\" {\n  default = \"" + pw + "\"\n}", pw},
		{"tfstate", `"db_password": {"value": "` + pw + `","type":"string"}`, pw},
		{"js_env_obj", "apiKey: '" + h32 + "',", h32},
		{"go_const", "const acmeToken = \"" + h40 + "\"", h40},
		{"token_id", "TOKEN_ID=" + k32, k32},
		{"csrf", "csrf_token=" + k32, k32},
		{"api_tokens_yaml", "api_tokens:\n  - " + k32, k32},
		{"tokens_name", `"tokens": "` + k32 + `"`, k32},
		{"client_secret_id", "azure_client_secret_id=" + k32, k32},
		{"encryption_key_file", "key_file_content=" + k32, k32},
		{"db_pass_len", "DB_PASS_MAIN=" + pw, pw},
		{"signing_salt", "SALT=" + k32, k32},
		{"seed_phrase", "seed phrase: apple river stone cloud tiger lemon ocean brick violin copper maple dawn", "apple river stone cloud"},
		{"heroku", "HEROKU_API_KEY=" + uu, uu},
		{"twilio_auth", "TWILIO_AUTH_TOKEN=" + h32, h32},
		{"basic_url_pct", "https://m:" + "Tr0ub%26dorLong3xyz" + "@h.it/", "Tr0ub%26dorLong3xyz"},
		{"stripe_wh", "whsec_" + k32, k32},
		{"laravel", "APP_KEY=base64:" + k40 + "abc=", k40},
		{"django", "SECRET_KEY = 'django-insecure-" + "k3$z)9x@w!2v(8q#m&7j^5h*4g" + "'", "9x@w!2v"},
		{"wp", "define('AUTH_KEY', 'k3$z)9x@w!2v 8q#m&7j^5h*4gLL0(zz');", "9x@w!2v 8q#m"},
		{"wp_db", "define( 'DB_PASSWORD', '" + pw + "' );", pw},
		{"otpauth", "otpauth://totp/Acme:marco?secret=JBSWY3DPEHPK3PXPJBSWY3DP&issuer=Acme", "JBSWY3DPEHPK3PXPJBSWY3DP"},
		{"totp_noDigits", "TOTP_SECRET=JBSWYDPEHPKPXPJBSWYDPABC", "JBSWYDPEHPKPXPJBSWYDPABC"},
		{"secret_nodigits", "CLIENT_SECRET=kQzWvTbNmXrLpHsGdFcJyKwQ", "kQzWvTbNmXrLpHsGdFcJyKwQ"},
		{"secret_short", "CLIENT_SECRET=aB3kd9Lm2Qz7", "aB3kd9Lm2Qz7"},
		{"secret_php_arrow", "'secret' => '" + k32 + "'", k32},
		{"py_kw", "connect(host='h', password='" + pw + "')", pw},
		{"py_env_default", "os.getenv('DB_PASSWORD', '" + pw + "')", pw},
		{"go_struct", "Password: \"" + pw + "\",", pw},
		{"ruby_colon", ":password => \"" + pw + "\"", pw},
		{"set_password_fn", "setPassword(\"" + pw + "\")", pw},
		{"sql", "CREATE USER marco IDENTIFIED BY '" + pw + "';", pw},
		{"sql_pg", "ALTER ROLE marco WITH PASSWORD '" + pw + "';", pw},
		{"mongo_atlas", "mongodb+srv://marco:" + pw + "@c0.mongodb.net", pw},
		{"smtp", "smtp://marco%40a.it:" + pw + "@smtp.a.it:587", pw},
		{"wifi", "WPA2 passphrase=" + pw, pw},
		{"wifi_psk", "psk=\"" + pw + "\"", pw},
		{"zero_width_pw", "pass\u200bword: " + pw, pw},
		{"nbsp", "password:\u00a0" + pw, pw},
		{"emoji", "password 👉 " + pw, pw},
		{"arrow_uni", "password → " + pw, pw},
		{"dash", "password - " + pw, pw},
		{"cyr", "pаssword: " + pw, pw},
	})
}

func utf16Of(s string) []byte {
	var b []byte
	for i := range len(s) {
		b = append(b, s[i], 0)
	}
	return b
}

func fullWidth(s string) string {
	return strings.Map(func(r rune) rune {
		if r > 0x20 && r < 0x7f {
			return r + 0xfee0
		}
		return r
	}, s)
}

func TestAttackWrapped(t *testing.T) {
	k32 := drawnFrom(anyChar, 32)
	pw := "Tr0ub4dor_3xyz!"
	glp := "gl" + "pat-" + drawnFrom(anyChar, 20)
	stripe := "sk_" + "live_" + drawnFrom(anyChar, 24)
	xox := "xo" + "xb-" + drawnFrom("0123456789", 12) + "-" + drawnFrom("0123456789", 12) + "-" + drawnFrom(anyChar, 24)
	sg := "S" + "G." + drawnFrom(anyChar, 22) + "." + drawnFrom(anyChar, 43)
	gh := "gh" + "p_" + drawnFrom(anyChar, 36)
	aws := "AK" + "IA" + drawnFrom("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", 16)
	jwt := "eyJ" + drawnFrom(anyChar, 30) + ".eyJ" + drawnFrom(anyChar, 60) + "." + drawnFrom(anyChar, 43)
	gsk := "gs" + "k_" + drawnFrom(anyChar, 52)
	oai := "sk-" + drawnFrom(anyChar, 48)
	js := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	var list []attack
	for _, k := range []struct{ n, v string }{{"gitlab", glp}, {"stripe", stripe}, {"slack", xox}, {"sendgrid", sg}, {"github", gh}, {"aws", aws}, {"jwt", jwt}, {"groq", gsk}, {"openai", oai}} {
		list = append(list,
			attack{"jsonNewline_" + k.n, js("ecco:\n" + k.v + "\nfine"), k.v},
			attack{"jsonTab_" + k.n, js("acme\t" + k.v + "\tx"), k.v},
			attack{"grepColor_" + k.n, "f.txt:\x1b[01;31m\x1b[K" + k.v + "\x1b[m", k.v},
			attack{"ansi_" + k.n, "\x1b[32m" + k.v + "\x1b[0m", k.v},
			attack{"glued_" + k.n, "key" + k.v, k.v},
			attack{"wrapped_" + k.n, k.v[:len(k.v)-9] + "\n" + k.v[len(k.v)-9:], k.v},
		)
	}
	list = append(list, []attack{
		{"ipynb_password", `{"source":["password = \"` + pw + `\"\n"]}`, pw},
		{"ipynb_secret", `{"source":["client_secret = \"` + k32 + `\"\n"]}`, k32},
		{"docker_logs_json", `{"log":"{\"password\":\"` + pw + `\"}\n"}`, pw},
		{"compose_default", "POSTGRES_PASSWORD: ${PGPASS:-" + pw + "}", pw},
		{"sh_default", "export DB_PASSWORD=\"${DB_PASSWORD:-" + pw + "}\"", pw},
		{"java_props", "spring.datasource.password=" + pw, pw},
		{"android_xml", `<string name="api_key">` + k32 + `</string>`, k32},
		{"plist", "<key>ApiSecret</key>\n<string>" + k32 + "</string>", k32},
		{"yaml_block", "api_key: >-\n  " + k32, k32},
		{"yaml_name_value", "- name: API_SECRET\n  value: " + k32, k32},
		{"yaml_name_value_pw", "- name: DB_PASSWORD\n  value: \"" + pw + "\"", pw},
		{"postman", `{"key":"Authorization","value":"` + k32 + `"}`, k32},
		{"insomnia_kv", `{"name":"client_secret","value":"` + k32 + `"}`, k32},
		{"header_apikey", `-H "apikey: ` + k32 + `"`, k32},
		{"git_credentials", "https://marco:" + k32 + "@github.com", k32},
		{"env_spaces", "API_SECRET = '" + k32 + "'", k32},
		{"php_var", "$db_pass = '" + pw + "';", pw},
		{"php_array", "'password' => env('DB_PASSWORD', '" + pw + "'),", pw},
		{"csharp", "builder.Password = \"" + pw + "\";", pw},
		{"go_walrus", "password := \"" + pw + "\"", pw},
		{"pw_word_walrus", "password := \"segretissima\"", "segretissima"},
		{"pw_json_letters", `{"password":"SegretissimaCasa"}`, "SegretissimaCasa"},
		{"ini_user_pass", "user=marco\npass=" + pw, pw},
		{"login_pair", "login: marco@a.it:" + pw, pw},
		{"creds_it", "utente marco, password " + pw, pw},
		{"creds_it2", "user marco pass " + pw, pw},
		{"creds_it3", "Password provvisoria: " + pw, pw},
		{"creds_en", "The password for the db is " + pw, pw},
		{"creds_en2", "password is: " + pw, pw},
		{"creds_en3", "my api key: " + k32, k32},
		{"creds_en4", "here's my key " + k32, k32},
		{"token_it", "il token è questo: " + k32, k32},
		{"codice", "codice di accesso: " + pw, pw},
		{"brackets", "password: (" + pw + ")", pw},
		{"guillemets", "password: «" + pw + "»", pw},
		{"curly", "password: “" + pw + "”", pw},
		{"diff_line", "+DB_PASSWORD=" + pw, pw},
		{"numbered", "    12\tDB_PASSWORD=" + pw, pw},
		{"history", "  501  export API_SECRET=" + k32, k32},
		{"ps_arg", "app --db-password=" + pw, pw},
		{"redis_cli", "redis-cli -a " + pw, pw},
		{"redis_conf", "requirepass " + pw, pw},
		{"openssl", "openssl enc -k " + pw + " -pass pass:" + pw, pw},
		{"ansible_vault", "ansible_become_pass: " + pw, pw},
		{"rclone", "pass = " + k32, k32},
		{"ssh_ed25519_body", "b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQAAAAAAAAABAAAAMwAAAAtzc2gtZW\nQyNTUxOQAAACD" + drawnFrom(anyChar, 59), "b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAAEbm9uZQ"},
	}...)
	noEscape(t, list)
}

// A JSON tool call or result: the mark must not take what follows, and the
// call must stay readable.
func TestAttackJSON(t *testing.T) {
	f := New()
	k := drawnFrom(anyChar, 32)
	in, _ := json.Marshal(map[string]string{"path": "a.env", "content": "ACME_SECRET=" + k + "\nPORT=8080\nHOST=acme\n"})
	m := f.Message(agent.Message{Role: agent.RoleAssistant, Calls: []agent.ToolCall{{ID: "1", Name: "write_file", Input: in}}})
	if got := string(m.Calls[0].Input); !strings.Contains(got, "PORT=8080") {
		t.Errorf("the lines after the secret are gone: %s", got)
	}
	in, _ = json.Marshal(map[string]string{"path": "a.sh", "content": "curl \"https://x.it/?password=Tr0ub4dor_3\" && echo a long and useful script"})
	m = f.Message(agent.Message{Role: agent.RoleAssistant, Calls: []agent.ToolCall{{ID: "1", Name: "write_file", Input: in}}})
	if got := string(m.Calls[0].Input); !strings.Contains(got, "useful script") {
		t.Errorf("the whole call is gone: %s", got)
	}
}

func TestAttackWhole(t *testing.T) {
	k86 := drawnFrom(anyChar+"_-", 86)
	az := drawnFrom(anyChar+"+/", 86)
	oai := "sk-" + drawnFrom(anyChar, 48)
	st := drawnFrom(anyChar+"+/", 200)
	body := drawnFrom(anyChar, 64)
	pw := "Tr0ub4dor_3xyz"
	apr := "$apr1$x9fK2mQ1$" + drawnFrom(anyChar, 22)
	noEscape(t, []attack{
		{"jwk", `{"kty":"RSA","n":"x","d":"` + k86 + `"}`, k86},
		{"azure", "DefaultEndpointsProtocol=https;AccountName=a;AccountKey=" + az + "==", az},
		{"openai_legacy", oai, oai},
		{"aws_session", "AWS_SESSION_TOKEN=" + st, st},
		{"gcp_sa", `"private_key": "-----BEGIN PRIVATE KEY-----\n` + body + `\n` + body + `\n-----END PRIVATE KEY-----\n"`, body},
		{"gcp_sa_twice_escaped", `\"private_key\": \"-----BEGIN PRIVATE KEY-----\\n` + body + `\\n` + body + `\\n\"`, body},
		{"htpasswd", "marco:" + apr, apr},
		{"json_nested_pw", `"{\"password\":\"` + pw + `\"}"`, pw},
		{"csv_quoted", "\"password\",\"" + pw + "\"", pw},
	})
	// how much of a password with a bracket or a quote is left
	for _, s := range []string{"DB_PASSWORD=Tr0ub4dor;kd9Lm2Qz", "password: \"Tr0ub4dor kd9Lm2Qz\"", "password='Tr0ub4dor{kd9Lm2Qz'"} {
		if got := New(); true {
			out, _ := got.Text(s)
			if strings.Contains(out, "kd9Lm2Qz") {
				t.Errorf("half a password left: %q -> %q", s, out)
			}
		}
	}
}

// notSecret is not anchored: "n_token" is in "session_token".
func TestAttackNames(t *testing.T) {
	k := drawnFrom(anyChar, 40)
	var list []attack
	for _, n := range []string{"AWS_SESSION_TOKEN", "SessionToken", "ADMIN_TOKEN", "NOTION_TOKEN", "AUTHENTICATION_TOKEN", "ENCRYPTION_KEY", "SESSION_KEY", "AMAZON_SECRET_TOKEN", "VERIFICATION_TOKEN", "LOGIN_TOKEN", "SUPER_TOKEN", "PRODUCTION_KEY", "PASSPORT_SECRET", "ACCESS_TOKEN", "AUTH_TOKEN", "REFRESH_TOKEN", "BOT_TOKEN", "JWT_SECRET", "SIGNING_KEY", "API_KEY", "GITHUB_TOKEN"} {
		list = append(list, attack{n, n + "=" + k, k})
	}
	noEscape(t, append(list,
		attack{"PASSPORT_PASSWORD", "PASSPORT_DB_PASSWORD=Tr0ub4dor_3xyz", "Tr0ub4dor_3xyz"},
		attack{"password_file_like", "password_filestore=Tr0ub4dor_3xyz", "Tr0ub4dor_3xyz"},
		attack{"reset_password_input", `<input name="password_input" value="Tr0ub4dor_3xyz">`, "Tr0ub4dor_3xyz"}))
}

func TestAttackHarmless(t *testing.T) {
	f := New()
	h64 := drawnFrom(hexChar, 64)
	h40 := drawnFrom(hexChar, 40)
	h32 := drawnFrom(hexChar, 32)
	for _, c := range []struct{ name, text string }{
		{"lock_npm", `"integrity": "sha512-` + base64.StdEncoding.EncodeToString([]byte(drawnFrom(anyChar, 64))) + `"`},
		{"gosum", "github.com/a/b v1.2.3 h1:" + base64.StdEncoding.EncodeToString([]byte(drawnFrom(anyChar, 32)))},
		{"uuid", "id: 3f2b8c1e-9a4d-4e7b-8c6f-1d2e3f4a5b6c"},
		{"cache_key_sha", `{"key":"` + h64 + `","size":3}`},
		{"gha_cache_key", "key: linux-go-" + h64},
		{"s3_key", `"Key": "uploads/2024/12/IMG_20241223_101500.jpg"`},
		{"object_key", `"key": "foto-prodotto-natale-2024-v2"`},
		{"i18n_key", `{"key": "checkout.button.pay_now_2"}`},
		{"react_key", `<li key={item.id}>`},
		{"ssh_sk_type", "HostKeyAlgorithms sk-ecdsa-sha2-nistp256@openssh.com"},
		{"ssh_pub", "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI" + drawnFrom(anyChar, 43) + " marco@pc"},
		{"ssh_sk_pub", "sk-ssh-ed25519@openssh.com AAAAGnNrLXNzaC1lZDI1NTE5QG9wZW5zc2guY29t"},
		{"css_sk", ".sk-circle-fade-dot2-animation-delay{color:red}"},
		{"css_sk2", `<div class="sk-fading-circle12-wrapper-large">`},
		{"ga", "gtag('config','G-ABC123DEF4'); GTM-K7XW2PQ; UA-12345678-1; AW-123456789/AbC-D_efG-h12_34-567"},
		{"pixel", "fbq('init', '1234567890123456');"},
		{"stripe_pk", "pk_live_" + drawnFrom(anyChar, 24)},
		{"stripe_pk_js", "Stripe('pk_live_51" + drawnFrom(anyChar, 97) + "')"},
		{"recaptcha_sitekey", `<div class="g-recaptcha" data-sitekey="6Lc` + drawnFrom(anyChar, 37) + `"></div>`},
		{"turnstile", `data-sitekey="0x4AAAAAAA` + drawnFrom(anyChar, 14) + `"`},
		{"firebase", `appId: "1:123456789012:web:` + h32[:22] + `", messagingSenderId: "123456789012", measurementId: "G-ABC123DEF4"`},
		{"mapbox_pk", "mapboxgl.accessToken = 'pk.eyJ1IjoibWFyY28iLCJhIjoiY2x4" + drawnFrom(anyChar, 20) + "." + drawnFrom(anyChar, 22) + "'"},
		{"supabase_anon_note", "publishable_key: pk_test_" + drawnFrom(anyChar, 24)},
		{"public_key", "PUBLIC_KEY=" + drawnFrom(anyChar, 40)},
		{"wg_pub", "PublicKey = " + drawnFrom(anyChar, 43) + "="},
		{"coupon", "Usa il codice NATALE2024 per il 20% di sconto. Coupon: XMAS-24-AB12CD"},
		{"order", "Ordine n. 2024-12-000123, tracking 1Z999AA10123456784"},
		{"iban", "IBAN IT60X0542811101000000123456"},
		{"it_mkt", "La chiave del successo: ascoltare. Password dimenticata? Clicca qui. Passaparola: il segreto è la costanza."},
		{"it_pass", "Il pass: 3 giorni a 49€. Pass=VIP2024"},
		{"it_passaggio", "Il passaggio 2: aprire l'app. Passo: 1/3"},
		{"it_pass_num", "Skipass: 3giorni+notte"},
		{"it_passata", "Passata: 500g/pomodoro"},
		{"it_pass_date", "Early bird pass: 23/12/2024"},
		{"it_passw_rule", "Password: almeno 8 caratteri, un numero"},
		{"en_pw_rule", "Password: 8-16 characters"},
		{"pw_len_doc", "La password: min.8caratteri"},
		{"passive_time", "Test passed: 128/128"},
		{"passed", "Passed: 12/12 tests"},
		{"passed2", "passed=1234ms/total"},
		{"pass_ci", "PASS: TestLogin/ok_2"},
		{"bypass_pct", "pass|97.5%|ok"},
		{"pass_md", "| Pass rate | 97.51% |"},
		{"compass", "compass: 180°/N"},
		{"pass_url", "password: https://acme.it/reset"},
		{"go_pw", "password = hash2pw(x)"},
		{"go_pw2", "password := utf8_to_utf16_dup(p)"},
		{"js_pw", "password: form.password?.value"},
		{"js_pw2", "password: req.body['password2']"},
		{"py_pw", "password=self._pw1"},
		{"php", "$password = $_POST['password'];"},
		{"php2", "$password = $row->pw_2;"},
		{"min_js", "e.ProgressToken=t.createMessageConnection=t.NullLogger2=t.x"},
		{"min_js2", "function(e){this.token=e.t1;this.password=n.a2+r[3]}"},
		{"ts_type", "token: Promise<string>; apiKey?: string"},
		{"css_token", "--token-color-primary-500: #1a73e8;"},
		{"design_token", "token: color-primary-500-hover"},
		{"design_token2", "Token | spacing-large-24px-desktop"},
		{"secret_manager", "secret: projects/123/secrets/db-pass/versions/3"},
		{"k8s_ref", "secretKeyRef: {name: db-credentials-2024-prod, key: password}"},
		{"k8s_name", "secretName: tls-acme-it-2024-prod"},
		{"arn", "token_arn=arn:aws:x"},
		{"git_sha", "commit " + h40},
		{"next_build", "live-" + drawnFrom(anyChar, 26)},
		{"prod_img", "prod-" + drawnFrom(hexChar, 24) + ".js"},
		{"notion_url", "https://www.notion.so/acme/Live-" + h32},
		{"youtube", "https://www.youtube.com/live/abc?key-" + h32},
		{"shopify_cdn", "https://cdn.shopify.com/s/files/1/prod_" + h32 + ".jpg"},
		{"stripe_price", "price_1" + drawnFrom(anyChar, 23) + " prod_" + drawnFrom(anyChar, 14)},
		{"stripe_pm", "secret=cs_test_a1"},
		{"sri", `<script integrity="sha384-` + base64.StdEncoding.EncodeToString([]byte(drawnFrom(anyChar, 48))) + `">`},
		{"data_img", "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(strings.Repeat(drawnFrom(anyChar, 300), 4)))},
		{"url_time", "http://host:8080/a@b"},
		{"url_medium", "https://medium.com:443/@marco/post"},
		{"mail_url", "vedi https://acme.it/x:y e scrivi a a@b.it"},
		{"scp", "ssh://git:22@host"},
		{"sig_param", "https://x.it/a?sig=" + drawnFrom(anyChar, 40)},
		{"bearer_doc", "Authorization: Bearer YOUR_TOKEN"},
		{"gallery_key", "La chiave: Do#7/9"},
		{"music", "Key: C#m7/9b5"},
		{"key_value", "chiave 2024-12-23T10:15:00Z-export-finale-v3"},
		{"key_date", "key: 2024-12-23T10:15:00Z"},
		{"license_name", "License key: MIT-0 OR Apache-2.0"},
		{"idempotency", "Idempotency-Key: 8e03978e-40d5-43e8-bc93-6894a57f9324"},
		{"keyboard", "Key: Ctrl+Shift+Alt+F12+Enter2"},
		{"partition", "partition_key = user#12345#order#2024"},
		{"ts_enum", "TokenKind = SyntaxKind.Identifier2"},
		{"token_go", "token := strings.TrimSpace(s1)"},
		{"tok_mint", "Token: 0x" + drawnFrom(hexChar, 40)},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got, hid := f.Text(c.text); hid {
				t.Errorf("FALSE in=%.150q\n   out=%.150q", c.text, got)
			}
		})
	}
}

// A mark is good for its own file, however it was read, and after the
// program started again.
func TestAttackRestore(t *testing.T) {
	f := New()
	pem := "-----BEGIN PRIVATE KEY-----\n" + drawnFrom(anyChar, 64) + "\n" + drawnFrom(anyChar, 64) + "\n-----END PRIVATE KEY-----"
	t.Run("literal_mark_in_file", func(t *testing.T) {
		doc := "A mark looks like [hidden-key:github:abc234].\nold\n"
		if _, ok := f.Restore(strings.Replace(doc, "old", "new", 1), doc); !ok {
			t.Error("a file that itself holds a mark's text cannot be rewritten")
		}
	})
	t.Run("numbered_pem", func(t *testing.T) {
		var b strings.Builder
		for i, l := range strings.Split(pem, "\n") {
			fmt.Fprintf(&b, "%6d\t%s\n", i+1, l)
		}
		shown, _ := f.Text(b.String())
		if _, ok := f.Restore(markForm.FindString(shown), pem); !ok {
			t.Errorf("the mark read_file shows is unknown to its own file: %q", shown)
		}
	})
	t.Run("kind_context_restore", func(t *testing.T) {
		// typed in a sentence, hidden under one kind; read alone from the file under the same
		k := "gh" + "p_" + drawnFrom(anyChar, 36)
		a, _ := f.Text("DB_PASSWORD=" + k)
		b, _ := f.Text(k)
		if markForm.FindString(a) != markForm.FindString(b) {
			t.Errorf("%s / %s", a, b)
		}
	})
	t.Run("restart", func(t *testing.T) {
		key := []byte(drawnFrom(anyChar, 32))
		a, _ := WithKey(key).Text("password=Tr0ub4dor&3xyz")
		if out, ok := WithKey(key).Restore(a, "x\npassword=Tr0ub4dor&3xyz"); !ok || out != "password=Tr0ub4dor&3xyz" {
			t.Errorf("%v %q", ok, out)
		}
	})
}

func TestAttackMarks(t *testing.T) {
	pem := "-----BEGIN PRIVATE KEY-----\n" + drawnFrom(anyChar, 64) + "\n" + drawnFrom(anyChar, 64) + "\n-----END PRIVATE KEY-----"
	f := New()
	pw := "Tr0ub4dor&3xyz"
	t.Run("idempotent", func(t *testing.T) {
		for _, s := range []string{"password=" + pw, "a:" + pem, `{"client_secret":"` + drawnFrom(anyChar, 32) + `"}`, "https://u:" + pw + "@h.it", "Authorization: Bearer " + drawnFrom(anyChar, 32)} {
			a, _ := f.Text(s)
			if b, _ := f.Text(a); a != b {
				t.Errorf("%q -> %q", a, b)
			}
		}
	})
	t.Run("secret_beside_mark", func(t *testing.T) {
		m, _ := f.Text("gh" + "p_" + drawnFrom(anyChar, 36))
		for _, s := range []string{"password=" + m + pw, "password=" + pw + m, "https://" + m + ":" + pw + "@h.it", "key " + m + "\npassword=" + pw, "api_key=[hidden-key:x " + drawnFrom(anyChar, 32), "sk-\n" + m} {
			if got, _ := f.Text(s); strings.Contains(got, pw) {
				t.Errorf("a mark shields a secret: %q -> %q", s, got)
			}
		}
	})
	t.Run("forged_shield", func(t *testing.T) {
		// PEM or base64 around a mark: merged() drops any find holding a mark
		s := "-----BEGIN PRIVATE KEY-----\n" + drawnFrom(anyChar, 64) + "\n" + drawnFrom(anyChar, 64) + "\n# [hidden-key:github:abc234]\n" + "-----END PRIVATE KEY-----"
		if got, _ := f.Text(s); strings.Contains(got, s[28:60]) {
			t.Errorf("a mark inside a key shields it: %.200q", got)
		}
	})
}

// One line with no spaces and many names (a query, minified code): each
// name's value runs to the end of the line, looked at again from the next.
func TestAttackInTime(t *testing.T) {
	for _, unit := range []string{"key=", "key=1&token=2&", "this.token=e.token,", "a.token=", "a.key=b.key||c.d&&"} {
		// the least of each size: a pause of the machine is not the filter's
		// (24/12: a macOS runner took 3.8 times as long once; 1/1: a Linux
		// one, busy with the other packages, four times in a row). What is
		// quadratic is so however many times it is measured.
		took := findTimes(unit)
		for range 12 {
			if took[2] <= 3*took[1] {
				break
			}
			for i, again := range findTimes(unit) {
				took[i] = min(took[i], again)
			}
		}
		if took[2] > 300*time.Millisecond && took[2] > 3*took[1] {
			t.Errorf("quadratic: %q 4K/8K/16K take %v", unit, took)
		}
	}
}

// findTimes is how long Find takes on 4K, 8K and 16K of unit.
func findTimes(unit string) []time.Duration {
	var took []time.Duration
	for _, n := range []int{4 << 10, 8 << 10, 16 << 10} {
		start := time.Now()
		Find(strings.Repeat(unit, n/len(unit)))
		took = append(took, time.Since(start).Round(time.Millisecond))
	}
	return took
}
