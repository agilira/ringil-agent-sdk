// Code generated from docstyle (go test ./docstyle -update). DO NOT EDIT.

export interface Margins {
  /** From 8 to 50. */
  top?: number;
  /** From 8 to 50. */
  right?: number;
  /** From 8 to 50. */
  bottom?: number;
  /** From 8 to 50. */
  left?: number;
}

export interface Page {
  /** A4 by default; Letter for the United States; A5 for menus and booklets. */
  size?: "A4" | "Letter" | "A5";
  /** Landscape for wide tables. */
  orientation?: "portrait" | "landscape";
  /** Margins in millimetres. */
  margins?: Margins;
}

export interface Fonts {
  /** The body text's typeface: a family of Google Fonts or one installed on this computer. At most 64. */
  body?: string;
  /** The titles' typeface: a family of Google Fonts or one installed on this computer. At most 64. */
  headings?: string;
  /** Code's typeface, monospaced: a family of Google Fonts or one installed on this computer. At most 64. */
  code?: string;
  /** The body text's size in points. From 8 to 24. */
  size?: number;
  /** The main title's size in points; the other titles follow in proportion (80%, 70%), never under the body's. Without it, 5/3 of the body's. From 12 to 48. */
  heading_size?: number;
  /** Code's size in points. Without it, 7/8 of the body's. From 8 to 18. */
  code_size?: number;
  /** The space between lines, as a multiple of the size: 1 single, 1.15, 1.5, 2 double. From 1 to 2. */
  line_height?: number;
  /** Where a paragraph has its space, three quarters of a line: after it by default, before it, both or none. */
  paragraphs?: "after" | "before" | "both" | "none";
}

export interface Colors {
  /** The body text. */
  text?: string;
  /** Secondary text: captions, dates, notes. */
  muted?: string;
  /** The brand colour: titles, rules, highlights. */
  accent?: string;
  /** The paper. */
  page?: string;
}

export interface Header {
  show?: boolean;
  /** An image beside the document, by its path from the document's folder. At most 512. */
  logo?: string;
  /** A line of text, such as the company's name. At most 120. */
  text?: string;
  /** A band of colour across the top, #rrggbb; empty for none. */
  band?: string;
  /** The header's text colour, #rrggbb; empty, the body text's. */
  text_color?: string;
}

export interface Footer {
  show?: boolean;
  /** At most 120. */
  text?: string;
  /** Page x of y. */
  page_numbers?: boolean;
}

export interface Headings {
  /** #rrggbb; empty, the accent. */
  color?: string;
  /** A thin line under each main title. */
  rule?: boolean;
}

export interface Tables {
  /** The header row's colour, #rrggbb. */
  header_fill?: string;
  /** The header row's text, #rrggbb. */
  header_text?: string;
  /** Rows of alternate shades. */
  zebra?: boolean;
  borders?: "none" | "rows" | "all";
}

export interface Background {
  /** A full-page image beside the document, by its path from the document's folder. At most 512. */
  image?: string;
  /** From 0.05 to 1. */
  opacity?: number;
}

export interface Watermark {
  /** Such as DRAFT or CONFIDENTIAL. At most 40. */
  text?: string;
  /** An image, by its path from the document's folder, in place of text. At most 512. */
  image?: string;
  /** Faint: 0.06 to 0.12 reads well. From 0.03 to 0.25. */
  opacity?: number;
  /** Degrees; -45 runs from bottom left to top right. From -90 to 90. */
  angle?: number;
}

export interface Style {
  /** The page: size, orientation, margins. */
  page?: Page;
  /** The typefaces and the body text's size. */
  fonts?: Fonts;
  /** The palette, as #rrggbb. */
  colors?: Colors;
  /** The header of every page. */
  header?: Header;
  /** The footer of every page. */
  footer?: Footer;
  /** How section titles look. */
  headings?: Headings;
  /** How tables look. */
  tables?: Tables;
  /** What is behind the text on every page. */
  background?: Background;
  /** A faint mark across every page, such as DRAFT. */
  watermark?: Watermark;
}

export const defaultStyle: Style = {
  page: {
    size: "A4",
    orientation: "portrait",
    margins: {
      top: 20,
      right: 20,
      bottom: 20,
      left: 20,
    },
  },
  fonts: {
    body: "Google Sans",
    headings: "Google Sans",
    code: "Google Sans Code",
    size: 12,
    line_height: 1.5,
  },
  colors: {
    text: "#1f2937",
    muted: "#4b5563",
    accent: "#3e5f8a",
    page: "#ffffff",
  },
  footer: {
    show: true,
    page_numbers: true,
  },
  tables: {
    header_fill: "#3e5f8a",
    header_text: "#ffffff",
    borders: "rows",
  },
  background: {
    opacity: 1,
  },
  watermark: {
    opacity: 0.08,
    angle: -45,
  },
};

export const defaultTypeface = "Google Sans";
export const codeTypeface = "Google Sans Code";

export const minContrast = 4.5;
export const minLargeContrast = 3;
export const minColumnMM = 90;
