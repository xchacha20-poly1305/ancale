package terminal

import "strings"

type l10nStrings struct {
	terminal           string
	clearTerminal      string
	clipboardRead      string
	clipboardReadAllow string
	clipboardReadDeny  string
	clipboardReadEmpty string
	copy               string
	paste              string
	selectAll          string
}

func (s l10nStrings) Terminal() string           { return s.terminal }
func (s l10nStrings) ClearTerminal() string      { return s.clearTerminal }
func (s l10nStrings) ClipboardRead() string      { return s.clipboardRead }
func (s l10nStrings) ClipboardReadAllow() string { return s.clipboardReadAllow }
func (s l10nStrings) ClipboardReadDeny() string  { return s.clipboardReadDeny }
func (s l10nStrings) ClipboardReadEmpty() string { return s.clipboardReadEmpty }
func (s l10nStrings) Copy() string               { return s.copy }
func (s l10nStrings) Paste() string              { return s.paste }
func (s l10nStrings) SelectAll() string          { return s.selectAll }

type l10nCatalog struct{}

var l10n l10nCatalog

func (l10nCatalog) In(locale string) l10nStrings {
	switch {
	case strings.HasPrefix(locale, "zh-Hant"), locale == "zh-TW", locale == "zh-HK", locale == "zh-MO":
		return l10nStrings{
			terminal:           "終端機",
			clearTerminal:      "清除",
			clipboardRead:      "讀取剪貼簿",
			clipboardReadAllow: "允許",
			clipboardReadDeny:  "拒絕",
			clipboardReadEmpty: "剪貼簿是空的。",
			copy:               "複製",
			paste:              "貼上",
			selectAll:          "全選",
		}
	case strings.HasPrefix(locale, "zh"):
		return l10nStrings{
			terminal:           "终端",
			clearTerminal:      "清除终端",
			clipboardRead:      "读取剪贴板",
			clipboardReadAllow: "允许",
			clipboardReadDeny:  "拒绝",
			clipboardReadEmpty: "剪贴板为空。",
			copy:               "复制",
			paste:              "粘贴",
			selectAll:          "全选",
		}
	case strings.HasPrefix(locale, "ja"):
		return l10nStrings{
			terminal:           "ターミナル",
			clearTerminal:      "ターミナルを消去",
			clipboardRead:      "クリップボードを読み取る",
			clipboardReadAllow: "許可",
			clipboardReadDeny:  "拒否",
			clipboardReadEmpty: "クリップボードは空です。",
			copy:               "コピー",
			paste:              "ペースト",
			selectAll:          "すべてを選択",
		}
	case strings.HasPrefix(locale, "es"):
		return l10nStrings{
			terminal:           "Terminal",
			clearTerminal:      "Limpiar terminal",
			clipboardRead:      "Leer el portapapeles",
			clipboardReadAllow: "Permitir",
			clipboardReadDeny:  "Denegar",
			clipboardReadEmpty: "El portapapeles está vacío.",
			copy:               "Copiar",
			paste:              "Pegar",
			selectAll:          "Seleccionar todo",
		}
	case strings.HasPrefix(locale, "pt"):
		return l10nStrings{
			terminal:           "Terminal",
			clearTerminal:      "Limpar terminal",
			clipboardRead:      "Ler área de transferência",
			clipboardReadAllow: "Permitir",
			clipboardReadDeny:  "Recusar",
			clipboardReadEmpty: "A área de transferência está vazia.",
			copy:               "Copiar",
			paste:              "Colar",
			selectAll:          "Selecionar tudo",
		}
	default:
		return l10nStrings{
			terminal:           "Terminal",
			clearTerminal:      "Clear",
			clipboardRead:      "Read Clipboard",
			clipboardReadAllow: "Allow",
			clipboardReadDeny:  "Deny",
			clipboardReadEmpty: "The clipboard is empty.",
			copy:               "Copy",
			paste:              "Paste",
			selectAll:          "Select All",
		}
	}
}
