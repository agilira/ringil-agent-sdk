// One icon set for the whole app: 24-unit box, 1.5 stroke (a file's 2),
// currentColor.
// Paths follow Lucide (ISC licence), drawn inline so nothing is fetched.
import { useId, useState, type ReactNode } from "react";
import { logos } from "./logos";
import { modelLogos } from "./modelLogos";
import { modelFamily } from "./modelFamily";
import { projectIcons } from "./projectIcons";

function Svg({
  size = 18,
  stroke = 1.5,
  children,
}: {
  size?: number;
  stroke?: number;
  children: ReactNode;
}) {
  return (
    <svg
      className="ico"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth={stroke}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      {children}
    </svg>
  );
}

type P = { size?: number };

// PaperclipIcon: files given to a context (lucide paperclip, 20/12)
export const PaperclipIcon = (p: P) => (
  <Svg {...p}>
    <path d="m16 6-8.414 8.586a2 2 0 0 0 2.829 2.829l8.414-8.586a4 4 0 1 0-5.657-5.657l-8.379 8.551a6 6 0 1 0 8.485 8.485l8.379-8.551" />
  </Svg>
);
export const ClockIcon = (p: P) => (
  <Svg {...p}>
    <circle cx="12" cy="12" r="9" />
    <path d="M12 7v5l3 2" />
  </Svg>
);
export const PlugIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 22v-5" />
    <path d="M9 8V2" />
    <path d="M15 8V2" />
    <path d="M18 8v5a4 4 0 0 1-4 4h-4a4 4 0 0 1-4-4V8Z" />
  </Svg>
);
export const WorkflowIcon = (p: P) => (
  <Svg {...p}>
    <rect width="8" height="8" x="3" y="3" rx="2" />
    <path d="M7 11v4a2 2 0 0 0 2 2h4" />
    <rect width="8" height="8" x="13" y="13" rx="2" />
  </Svg>
);
// AtSignIcon: a file named in the message being written (lucide at-sign)
export const AtSignIcon = (p: P) => (
  <Svg {...p}>
    <circle cx="12" cy="12" r="4" />
    <path d="M16 8v5a3 3 0 0 0 6 0v-1a10 10 0 1 0-4 8" />
  </Svg>
);
export const FolderIcon = (p: P) => (
  <Svg {...p}>
    <path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z" />
  </Svg>
);
// FolderAddIcon is a new place's, the sidebar's: a folder, its + at the
// bottom right (16/12, Antonio; lucide's strokes).
export const FolderAddIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 20H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H20a2 2 0 0 1 2 2v4" />
    <path d="M18 14v6" />
    <path d="M15 17h6" />
  </Svg>
);
// FolderPlusIcon and FolderMinusIcon: into a project, out of it (lucide
// folder-plus, folder-minus).
export const FolderPlusIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 10v6" />
    <path d="M9 13h6" />
    <path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z" />
  </Svg>
);
export const FolderMinusIcon = (p: P) => (
  <Svg {...p}>
    <path d="M9 13h6" />
    <path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z" />
  </Svg>
);
export const BotIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 8V4H8" />
    <rect width="16" height="12" x="4" y="8" rx="2" />
    <path d="M2 14h2" />
    <path d="M20 14h2" />
    <path d="M15 13v2" />
    <path d="M9 13v2" />
  </Svg>
);
export const SettingsIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z" />
    <circle cx="12" cy="12" r="3" />
  </Svg>
);
export const PanelIcon = (p: P) => (
  <Svg {...p}>
    <rect width="19" height="14" x="2.5" y="5" rx="2.5" />
    <path d="M9 5v14" />
  </Svg>
);
// PanelRightIcon is the panel at the right's, the sidebar's turned
export const PanelRightIcon = (p: P) => (
  <Svg {...p}>
    <rect width="19" height="14" x="2.5" y="5" rx="2.5" />
    <path d="M15 5v14" />
  </Svg>
);
export const SearchIcon = (p: P) => (
  <Svg {...p}>
    <path d="m21 21-4.34-4.34" />
    <circle cx="11" cy="11" r="8" />
  </Svg>
);
// LogoIcon is Ringil's star (11/12): its rays a third thicker than the
// logo's, to be read at a button's size; the text's colour, as the icons
export const LogoIcon = (p: P) => (
  <svg
    className="ico"
    width={p.size ?? 18}
    height={p.size ?? 18}
    viewBox="0 0 500 500"
    fill="currentColor"
    aria-hidden="true"
    focusable="false"
  >
    <polygon points="250.00,0.00 276.66,205.13 250.00,250.00 223.34,205.13" />
    <polygon points="250.00,500.00 276.66,294.87 250.00,250.00 223.34,294.87" />
    <polygon points="0.00,250.00 205.13,223.34 250.00,250.00 205.13,276.66" />
    <polygon points="500.00,250.00 294.87,223.34 250.00,250.00 294.87,276.66" />
    <polygon points="394.87,105.13 287.05,222.94 250.00,250.00 269.62,200.39" />
    <polygon points="394.87,394.87 269.62,299.61 250.00,250.00 287.05,277.06" />
    <polygon points="105.13,394.87 212.95,277.06 250.00,250.00 230.38,299.61" />
    <polygon points="105.13,105.13 230.38,200.39 250.00,250.00 212.95,222.94" />
    <circle cx="250" cy="250" r="10" />
  </svg>
);
export const MoreIcon = (p: P) => (
  <Svg {...p}>
    <circle cx="12" cy="12" r="1" />
    <circle cx="19" cy="12" r="1" />
    <circle cx="5" cy="12" r="1" />
  </Svg>
);
export const PinIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 17v5" />
    <path d="M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z" />
  </Svg>
);

export const ModelsIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 20v2" />
    <path d="M12 2v2" />
    <path d="M17 20v2" />
    <path d="M17 2v2" />
    <path d="M2 12h2" />
    <path d="M2 17h2" />
    <path d="M2 7h2" />
    <path d="M20 12h2" />
    <path d="M20 17h2" />
    <path d="M20 7h2" />
    <path d="M7 20v2" />
    <path d="M7 2v2" />
    <rect x="4" y="4" width="16" height="16" rx="2" />
    <rect x="8" y="8" width="8" height="8" rx="1" />
  </Svg>
);
export const KeyIcon = (p: P) => (
  <Svg {...p}>
    <path d="M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z" />
    <circle cx="16.5" cy="7.5" r=".5" fill="currentColor" />
  </Svg>
);
export const WalletIcon = (p: P) => (
  <Svg {...p}>
    <path d="M19 7V4a1 1 0 0 0-1-1H5a2 2 0 0 0 0 4h15a1 1 0 0 1 1 1v4h-3a2 2 0 0 0 0 4h3a1 1 0 0 0 1-1v-2a1 1 0 0 0-1-1" />
    <path d="M3 5v14a2 2 0 0 0 2 2h15a1 1 0 0 0 1-1v-4" />
  </Svg>
);
export const ChartIcon = (p: P) => (
  <Svg {...p}>
    <path d="M3 3v16a2 2 0 0 0 2 2h16" />
    <path d="M18 17V9" />
    <path d="M13 17V5" />
    <path d="M8 17v-3" />
  </Svg>
);
export const InstructionsIcon = (p: P) => (
  <Svg {...p}>
    <path d="M15 12h-5" />
    <path d="M15 8h-5" />
    <path d="M19 17V5a2 2 0 0 0-2-2H4" />
    <path d="M8 21h12a2 2 0 0 0 2-2v-1a1 1 0 0 0-1-1H11a1 1 0 0 0-1 1v1a2 2 0 1 1-4 0V5a2 2 0 1 0-4 0v2a1 1 0 0 0 1 1h3" />
  </Svg>
);
export const MicIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 19v3" />
    <path d="M19 10v2a7 7 0 0 1-14 0v-2" />
    <rect x="9" y="2" width="6" height="13" rx="3" />
  </Svg>
);
export const MemoryIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 18V5" />
    <path d="M15 13a4.17 4.17 0 01-3-4 4.17 4.17 0 01-3 4" />
    <path d="M17.707 6.294A3 3 0 1012 5a3 3 0 10-5.707 1.294" />
    <path d="M17.996 5.125a4 4 0 012.526 5.77" />
    <path d="M18 18a4 4 0 002-7.465" />
    <path d="M19.967 17.482a4 4 0 11-7.967.517 4 4 0 11-7.967-.517" />
    <path d="M6 18a4 4 0 01-2-7.465" />
    <path d="M6.004 5.125a4 4 0 00-2.526 5.77" />
  </Svg>
);
export const ChannelsIcon = (p: P) => (
  <Svg {...p}>
    <path d="M16 10a2 2 0 0 1-2 2H6.828a2 2 0 0 0-1.414.586l-2.202 2.202A.71.71 0 0 1 2 14.286V4a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z" />
    <path d="M20 9a2 2 0 0 1 2 2v10.286a.71.71 0 0 1-1.212.502l-2.202-2.202A2 2 0 0 0 17.172 19H10a2 2 0 0 1-2-2v-1" />
  </Svg>
);
export const ComposioIcon = (p: P) => (
  <Svg {...p}>
    <path d="M10 22V7a1 1 0 0 0-1-1H4a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5a1 1 0 0 0-1-1H2" />
    <rect x="14" y="2" width="8" height="8" rx="1" />
  </Svg>
);
export const ArchiveIcon = (p: P) => (
  <Svg {...p}>
    <rect width="20" height="5" x="2" y="3" rx="1" />
    <path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8" />
    <path d="M10 12h4" />
  </Svg>
);
export const ArchiveRestoreIcon = (p: P) => (
  <Svg {...p}>
    <rect width="20" height="5" x="2" y="3" rx="1" />
    <path d="M4 8v11a2 2 0 0 0 2 2h2" />
    <path d="M20 8v11a2 2 0 0 1-2 2h-2" />
    <path d="m9 15 3-3 3 3" />
    <path d="M12 12v9" />
  </Svg>
);
export const BackIcon = (p: P) => (
  <Svg {...p}>
    <path d="m12 19-7-7 7-7" />
    <path d="M19 12H5" />
  </Svg>
);
export const PlusIcon = (p: P) => (
  <Svg {...p}>
    <path d="M5 12h14" />
    <path d="M12 5v14" />
  </Svg>
);
// MaximizeIcon: a Canvas's full screen, the page alone (lucide maximize-2)
export const MaximizeIcon = (p: P) => (
  <Svg {...p}>
    <path d="M15 3h6v6" />
    <path d="m21 3-7 7" />
    <path d="m3 21 7-7" />
    <path d="M9 21H3v-6" />
  </Svg>
);
// SpacingIcon: a document's lines and paragraphs apart, its bar's
// Spacing (lucide list-chevrons-up-down)
export const SpacingIcon = (p: P) => (
  <Svg {...p}>
    <path d="M3 5h8" />
    <path d="M3 12h8" />
    <path d="M3 19h8" />
    <path d="m15 8 3-3 3 3" />
    <path d="m15 16 3 3 3-3" />
  </Svg>
);
// MinimizeIcon: a Canvas's full screen left, back beside the chat
// (lucide minimize-2)
export const MinimizeIcon = (p: P) => (
  <Svg {...p}>
    <path d="m14 10 7-7" />
    <path d="M20 10h-6V4" />
    <path d="m3 21 7-7" />
    <path d="M4 14h6v6" />
  </Svg>
);
// PencilSparklesIcon: an artifact edited in its Canvas, the wand's
// sparkles beside the pencil (S, Antonio 19/12 night: as the Create)
export const PencilSparklesIcon = (p: P) => (
  <Svg {...p}>
    <path d="M17.17 3.83a2.83 2.83 0 1 1 4 4L8 21l-5 1 1-5z" />
    <path d="m14.5 6.5 3 3" />
    <path d="M19 14v4" />
    <path d="M17 16h4" />
    <path d="M5 3v2" />
    <path d="M4 4h2" />
  </Svg>
);
// PenLineIcon: a pen writing a line, for working notes (lucide pen-line)
// WandIcon: what a message asks to make, the composer's Create (lucide
// wand-sparkles)
export const WandIcon = (p: P) => (
  <Svg {...p}>
    <path d="m21.64 3.64-1.28-1.28a1.21 1.21 0 0 0-1.72 0L2.36 18.64a1.21 1.21 0 0 0 0 1.72l1.28 1.28a1.2 1.2 0 0 0 1.72 0L21.64 5.36a1.2 1.2 0 0 0 0-1.72" />
    <path d="m14 7 3 3" />
    {/* its stars, apart: the Create's button makes them shine */}
    <g className="wand-star">
      <path d="M5 6v4" />
      <path d="M7 8H3" />
    </g>
    <g className="wand-star">
      <path d="M19 14v4" />
      <path d="M21 16h-4" />
    </g>
    <g className="wand-star">
      <path d="M10 2v2" />
      <path d="M11 3H9" />
    </g>
  </Svg>
);
export const PenLineIcon = (p: P) => (
  <Svg {...p}>
    <path d="M13 21h8" />
    <path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z" />
  </Svg>
);
// SquarePenIcon: a square with a pen, a new session (lucide square-pen):
// a + beside the star of the menu read as one more star (11/12)
export const SquarePenIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7" />
    <path d="M18.375 2.625a1 1 0 0 1 3 3l-9.013 9.014a2 2 0 0 1-.853.505l-2.873.84a.5.5 0 0 1-.62-.62l.84-2.873a2 2 0 0 1 .506-.852z" />
  </Svg>
);
// BookOpenIcon: a skill, what the agent reads and follows (lucide
// book-open); BookPlusIcon: one to make (lucide book-plus) (15/12)
export const BookOpenIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 7v14" />
    <path d="M3 18a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1h5a4 4 0 0 1 4 4 4 4 0 0 1 4-4h5a1 1 0 0 1 1 1v13a1 1 0 0 1-1 1h-6a3 3 0 0 0-3 3 3 3 0 0 0-3-3z" />
  </Svg>
);
export const BookPlusIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 7v6" />
    <path d="M15 10H9" />
    <path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H19a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H6.5a1 1 0 0 1 0-5H20" />
  </Svg>
);
export const XIcon = (p: P) => (
  <Svg {...p}>
    <path d="M18 6 6 18" />
    <path d="m6 6 12 12" />
  </Svg>
);
export const FilmIcon = (p: P) => (
  <Svg {...p}>
    <rect width="18" height="18" x="3" y="3" rx="2" />
    <path d="M7 3v18" />
    <path d="M3 7.5h4" />
    <path d="M3 12h18" />
    <path d="M3 16.5h4" />
    <path d="M17 3v18" />
    <path d="M17 7.5h4" />
    <path d="M17 16.5h4" />
  </Svg>
);
export const MinimiseIcon = (p: P) => (
  <Svg {...p}>
    <path d="M5 12h14" />
  </Svg>
);
export const MaximiseIcon = (p: P) => (
  <Svg {...p}>
    <rect width="14" height="14" x="5" y="5" rx="1.5" />
  </Svg>
);
export const BookmarkIcon = (p: P) => (
  <Svg {...p}>
    <path d="m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2Z" />
  </Svg>
);
export const BookmarkCheckIcon = (p: P) => (
  <Svg {...p}>
    <path d="m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2Z" />
    <path d="m9 10 2 2 4-4" />
  </Svg>
);
export const PlayIcon = (p: P) => (
  <Svg {...p}>
    <path d="M6 3v18l14-9Z" />
  </Svg>
);
export const CheckIcon = (p: P) => (
  <Svg {...p}>
    <path d="M20 6 9 17l-5-5" />
  </Svg>
);
// FilterIcon: a list's filter, its lines shorter down (a typefaces'
// list's kinds, 18/12)
export const FilterIcon = (p: P) => (
  <Svg {...p}>
    <path d="M3 6h18M7 12h10M10 18h4" />
  </Svg>
);
export const ChevronDownIcon = (p: P) => (
  <Svg {...p}>
    <path d="m6 9 6 6 6-6" />
  </Svg>
);
export const ChevronLeftIcon = (p: P) => (
  <Svg {...p}>
    <path d="m15 3-8.5 9 8.5 9" />
  </Svg>
);
export const ChevronRightIcon = (p: P) => (
  <Svg {...p}>
    <path d="m9 3 8.5 9-8.5 9" />
  </Svg>
);
export const ArrowUpIcon = (p: P) => (
  <Svg {...p}>
    <path d="m5 12 7-7 7 7" />
    <path d="M12 19V5" />
  </Svg>
);
// AudioLinesIcon is voice mode: a talk, not a dictation.
export const AudioLinesIcon = (p: P) => (
  <Svg {...p}>
    <path d="M2 10v3" />
    <path d="M6 6v11" />
    <path d="M10 3v18" />
    <path d="M14 8v7" />
    <path d="M18 5v13" />
    <path d="M22 10v3" />
  </Svg>
);
export const ArrowDownIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 5v14" />
    <path d="m19 12-7 7-7-7" />
  </Svg>
);
// SelectIcon: a list's selection (Lucide square-check)
export const SelectIcon = (p: P) => (
  <Svg {...p}>
    <rect x="3" y="3" width="18" height="18" rx="2" />
    <path d="m9 12 2 2 4-4" />
  </Svg>
);
// SortIcon: a list's order (Lucide arrow-up-down)
export const SortIcon = (p: P) => (
  <Svg {...p}>
    <path d="m21 16-4 4-4-4" />
    <path d="M17 20V4" />
    <path d="m3 8 4-4 4 4" />
    <path d="M7 4v16" />
  </Svg>
);
export const StopIcon = (p: P) => (
  <Svg {...p}>
    <rect
      x="7"
      y="7"
      width="10"
      height="10"
      rx="1.5"
      fill="currentColor"
      stroke="none"
    />
  </Svg>
);
export const CopyIcon = (p: P) => (
  <Svg {...p}>
    <rect width="14" height="14" x="8" y="8" rx="2" ry="2" />
    <path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2" />
  </Svg>
);
export const SpeakerIcon = (p: P) => (
  <Svg {...p}>
    <path d="M11 4.702a.705.705 0 0 0-1.203-.498L6.413 7.587A1.4 1.4 0 0 1 5.416 8H3a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2.416a1.4 1.4 0 0 1 .997.413l3.383 3.384A.705.705 0 0 0 11 19.298z" />
    <path d="M16 9a5 5 0 0 1 0 6" />
  </Svg>
);
// LayoutListIcon and LayoutMasonryIcon are a page shown as a list, or as
// a grid of pictures of their own shapes (lucide list, layout-dashboard).
export const LayoutListIcon = (p: P) => (
  <Svg {...p}>
    <path d="M3 6h.01" />
    <path d="M3 12h.01" />
    <path d="M3 18h.01" />
    <path d="M8 6h13" />
    <path d="M8 12h13" />
    <path d="M8 18h13" />
  </Svg>
);
// LayoutGridIcon is a page of cards all alike (lucide layout-grid).
export const LayoutGridIcon = (p: P) => (
  <Svg {...p}>
    <rect width="7" height="7" x="3" y="3" rx="1" />
    <rect width="7" height="7" x="14" y="3" rx="1" />
    <rect width="7" height="7" x="14" y="14" rx="1" />
    <rect width="7" height="7" x="3" y="14" rx="1" />
  </Svg>
);
export const LayoutMasonryIcon = (p: P) => (
  <Svg {...p}>
    <rect width="7" height="9" x="3" y="3" rx="1" />
    <rect width="7" height="5" x="14" y="3" rx="1" />
    <rect width="7" height="9" x="14" y="12" rx="1" />
    <rect width="7" height="5" x="3" y="16" rx="1" />
  </Svg>
);
// SpeakerLoudIcon is a sound played loud (a player's volume, high).
export const SpeakerLoudIcon = (p: P) => (
  <Svg {...p}>
    <path d="M11 4.702a.705.705 0 0 0-1.203-.498L6.413 7.587A1.4 1.4 0 0 1 5.416 8H3a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2.416a1.4 1.4 0 0 1 .997.413l3.383 3.384A.705.705 0 0 0 11 19.298z" />
    <path d="M16 9a5 5 0 0 1 0 6" />
    <path d="M19.364 18.364a9 9 0 0 0 0-12.728" />
  </Svg>
);
// SpeakerOffIcon is a sound turned off (a player's mute).
export const SpeakerOffIcon = (p: P) => (
  <Svg {...p}>
    <path d="M11 4.702a.705.705 0 0 0-1.203-.498L6.413 7.587A1.4 1.4 0 0 1 5.416 8H3a1 1 0 0 0-1 1v6a1 1 0 0 0 1 1h2.416a1.4 1.4 0 0 1 .997.413l3.383 3.384A.705.705 0 0 0 11 19.298z" />
    <path d="m22 9-6 6" />
    <path d="m16 9 6 6" />
  </Svg>
);
// ExpandIcon and ShrinkIcon are a player's whole screen, in and out.
export const ExpandIcon = (p: P) => (
  <Svg {...p}>
    <path d="M8 3H5a2 2 0 0 0-2 2v3" />
    <path d="M21 8V5a2 2 0 0 0-2-2h-3" />
    <path d="M3 16v3a2 2 0 0 0 2 2h3" />
    <path d="M16 21h3a2 2 0 0 0 2-2v-3" />
  </Svg>
);
export const ShrinkIcon = (p: P) => (
  <Svg {...p}>
    <path d="M8 3v3a2 2 0 0 1-2 2H3" />
    <path d="M21 8h-3a2 2 0 0 1-2-2V3" />
    <path d="M3 16h3a2 2 0 0 1 2 2v3" />
    <path d="M16 21v-3a2 2 0 0 1 2-2h3" />
  </Svg>
);
// FileCogIcon: a file of a kind not known (an artifact's "other",
// 16/12, Antonio), drawn as FileIcon
export const FileCogIcon = (p: P) => (
  <Svg {...p} stroke={2}>
    <path d="M14 2v4a2 2 0 0 0 2 2h4" />
    <path d="m2.305 15.53.923-.382" />
    <path d="m3.228 12.852-.924-.383" />
    <path d="M4.677 21.5a2 2 0 0 0 1.313.5H18a2 2 0 0 0 2-2V7l-5-5H6a2 2 0 0 0-2 2v2.5" />
    <path d="m4.852 11.228-.383-.923" />
    <path d="m4.852 16.772-.383.924" />
    <path d="m7.148 11.228.383-.923" />
    <path d="m7.53 17.696-.382-.924" />
    <path d="m8.772 12.852.923-.383" />
    <path d="m8.772 15.148.923.383" />
    <circle cx="6" cy="14" r="3" />
  </Svg>
);
// FileIcon: a file, everywhere one is (16/12, Antonio: Lucide's file,
// its stroke 2)
export const FileIcon = (p: P) => (
  <Svg {...p} stroke={2}>
    <path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z" />
    <path d="M14 2v4a2 2 0 0 0 2 2h4" />
  </Svg>
);
// Sheet: a Word, Excel, PowerPoint or PDF file, a full sheet with its sign
// cut out of it, so any ground shows through (30/12, Antonio; our drawing,
// never the programs' logos).
let nextSheetMask = 0;

function Sheet({
  sign,
  size = 18,
  children,
}: {
  sign: string;
  size?: number;
  children: ReactNode;
}) {
  // module counter so separate React roots in the same document never collide
  const [maskN] = useState(() => ++nextSheetMask);
  const cut = `sheet-${sign}-${maskN}`;
  return (
    <svg
      className="ico"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      <mask id={cut} maskUnits="userSpaceOnUse" width="24" height="24">
        <rect width="24" height="24" fill="#fff" />
        <g stroke="#000" strokeWidth={1.5}>
          {children}
        </g>
      </mask>
      <path
        fill="currentColor"
        mask={`url(#${cut})`}
        d="M6 1.5h8V6a3 3 0 0 0 3 3h4v11a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 20V4.5a3 3 0 0 1 3-3Z"
      />
      <path
        fill="currentColor"
        opacity={0.55}
        d="M16 1.9 20.6 7H17a1 1 0 0 1-1-1Z"
      />
    </svg>
  );
}
export const WordIcon = (p: P) => (
  <Sheet sign="word" {...p}>
    <path d="M7.5 13h9M7.5 17.5h5.5" strokeWidth={2} />
  </Sheet>
);
export const ExcelIcon = (p: P) => (
  <Sheet sign="excel" {...p}>
    <path d="M7 12.2h10v7H7ZM12 12.2v7M7 15.7h10" />
  </Sheet>
);
// PowerPointIcon's sign: slides on their stand
export const PowerPointIcon = (p: P) => (
  <Sheet sign="powerpoint" {...p}>
    <path d="M6.8 11.8h10.4" />
    <path d="M8 11.8h8v4.4H8Z" fill="#000" />
    <path d="m9.4 19.8 2.6-2.6 2.6 2.6" />
  </Sheet>
);
export const PdfIcon = (p: P) => (
  <Sheet sign="pdf" {...p}>
    <path d="M6 18.6v-5h1.1a1.5 1.5 0 0 1 0 3H6M10.9 18.6v-5h.6a2.3 2.5 0 0 1 0 5ZM16 18.6v-5h2.4M16 16.2h2" />
  </Sheet>
);
export const GlobeIcon = (p: P) => (
  <Svg {...p}>
    <circle cx="12" cy="12" r="10" />
    <path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20" />
    <path d="M2 12h20" />
  </Svg>
);
export const CodeIcon = (p: P) => (
  <Svg {...p}>
    <path d="m18 16 4-4-4-4" />
    <path d="m6 8-4 4 4 4" />
    <path d="m14.5 4-5 16" />
  </Svg>
);
// PresentationIcon: slides, the composer's Create (lucide presentation)
export const PresentationIcon = (p: P) => (
  <Svg {...p}>
    <path d="M2 3h20" />
    <path d="M21 3v11a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V3" />
    <path d="m7 21 5-5 5 5" />
  </Svg>
);
export const SheetIcon = (p: P) => (
  <Svg {...p}>
    <rect width="18" height="18" x="3" y="3" rx="2" ry="2" />
    <path d="M3 9h18" />
    <path d="M3 15h18" />
    <path d="M9 9v12" />
    <path d="M15 9v12" />
  </Svg>
);
export const ImageIcon = (p: P) => (
  <Svg {...p}>
    <rect width="18" height="18" x="3" y="3" rx="2" ry="2" />
    <circle cx="9" cy="9" r="2" />
    <path d="m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21" />
  </Svg>
);
export const ImagePlusIcon = (p: P) => (
  <Svg {...p}>
    <path d="M16 5h6" />
    <path d="M19 2v6" />
    <path d="M21 11.5V19a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h7.5" />
    <path d="m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21" />
    <circle cx="9" cy="9" r="2" />
  </Svg>
);
export const EyeIcon = (p: P) => (
  <Svg {...p}>
    <path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0" />
    <circle cx="12" cy="12" r="3" />
  </Svg>
);
// EyeOffIcon: taken out of sight (a line off the sidebar, 16/12)
export const EyeOffIcon = (p: P) => (
  <Svg {...p}>
    <path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49" />
    <path d="M14.084 14.158a3 3 0 0 1-4.242-4.242" />
    <path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143" />
    <path d="m2 2 20 20" />
  </Svg>
);
export const FolderOpenIcon = (p: P) => (
  <Svg {...p}>
    <path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2" />
  </Svg>
);
// DeviceIcon is "on this device" (14/12, Antonio): a file opened by the
// computer's own app, out of Ringil
export const DeviceIcon = (p: P) => (
  <Svg {...p}>
    <path d="M18 8V6a2 2 0 0 0-2-2H4a2 2 0 0 0-2 2v7a2 2 0 0 0 2 2h8" />
    <path d="M10 19v-3.96 3.15" />
    <path d="M7 19h5" />
    <rect width="6" height="10" x="16" y="12" rx="2" />
  </Svg>
);
export const ExternalLinkIcon = (p: P) => (
  <Svg {...p}>
    <path d="M15 3h6v6" />
    <path d="M10 14 21 3" />
    <path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6" />
  </Svg>
);
export const DownloadIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 15V3" />
    <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
    <path d="m7 10 5 5 5-5" />
  </Svg>
);
export const UploadIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 3v12" />
    <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" />
    <path d="m17 8-5-5-5 5" />
  </Svg>
);
// ShareIcon: a copy sent to others (Lucide's share)
export const ShareIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 2v13" />
    <path d="m16 6-4-4-4 4" />
    <path d="M4 12v8a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-8" />
  </Svg>
);
export const PaletteIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 22a1 1 0 0 1 0-20 10 9 0 0 1 10 9 5 5 0 0 1-5 5h-2.25a1.75 1.75 0 0 0-1.4 2.8l.3.4a1.75 1.75 0 0 1-1.4 2.8z" />
    <circle cx="13.5" cy="6.5" r=".5" fill="currentColor" />
    <circle cx="17.5" cy="10.5" r=".5" fill="currentColor" />
    <circle cx="6.5" cy="12.5" r=".5" fill="currentColor" />
    <circle cx="8.5" cy="7.5" r=".5" fill="currentColor" />
  </Svg>
);
// MessagesIcon: two round bubbles, a talk: Ask Ringil (lucide
// messages-circle; 18/12, Antonio)
export const MessagesIcon = (p: P) => (
  <Svg {...p}>
    <path d="M19.95 10.05a7 7 0 0 1 1.412 7.872 1 1 0 0 0-.058.787l.675 2.089a1 1 0 0 1-1.236 1.168l-2.155-.631a1 1 0 0 0-.745.06 7 7 0 0 1-7.793-1.445" />
    <path d="M2.696 12.708a1 1 0 0 0-.058-.785 7 7 0 1 1 3.518 3.473 1 1 0 0 0-.744-.061l-2.155.63a1 1 0 0 1-1.236-1.167z" />
  </Svg>
);
export const MessageIcon = (p: P) => (
  <Svg {...p}>
    <path d="M7.9 20A9 9 0 1 0 4 16.1L2 22Z" />
  </Svg>
);
// MessagePlusIcon: a bubble with a + (lucide message-circle-plus)
export const MessagePlusIcon = (p: P) => (
  <Svg {...p}>
    <path d="M7.9 20A9 9 0 1 0 4 16.1L2 22Z" />
    <path d="M8 12h8" />
    <path d="M12 8v8" />
  </Svg>
);
export const SunIcon = (p: P) => (
  <Svg {...p}>
    <circle cx="12" cy="12" r="4" />
    <path d="M12 2v2" />
    <path d="M12 20v2" />
    <path d="m4.93 4.93 1.41 1.41" />
    <path d="m17.66 17.66 1.41 1.41" />
    <path d="M2 12h2" />
    <path d="M20 12h2" />
    <path d="m6.34 17.66-1.41 1.41" />
    <path d="m19.07 4.93-1.41 1.41" />
  </Svg>
);
export const MoonIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z" />
  </Svg>
);
// LaptopIcon is a workspace's: a folder of the person's own computer
// (lucide's laptop-minimal), apart from a project's folder (14/12).
export const LaptopIcon = (p: P) => (
  <Svg {...p}>
    <rect width="18" height="12" x="3" y="4" rx="2" ry="2" />
    <line x1="2" x2="22" y1="20" y2="20" />
  </Svg>
);
export const MonitorIcon = (p: P) => (
  <Svg {...p}>
    <rect width="20" height="14" x="2" y="3" rx="2" />
    <path d="M8 21h8" />
    <path d="M12 17v4" />
  </Svg>
);
export const LayersIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83Z" />
    <path d="m22 17.65-9.17 4.16a2 2 0 0 1-1.66 0L2 17.65" />
    <path d="m22 12.65-9.17 4.16a2 2 0 0 1-1.66 0L2 12.65" />
  </Svg>
);
// GalleryIcon: cards stacked, the gallery's collection, apart from a
// chat's picture (16/12, Antonio; lucide gallery-vertical-end)
export const GalleryIcon = (p: P) => (
  <Svg {...p}>
    <path d="M7 2h10" />
    <path d="M5 6h14" />
    <rect width="18" height="12" x="3" y="10" rx="2" />
  </Svg>
);
// FolderBoxIcon: a folder with a box, a project, told apart from a
// folder of one's own when closed (16/12, Antonio; lucide folder-box)
export const FolderBoxIcon = (p: P) => (
  <Svg {...p}>
    <path d="M8.25 20H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H20a2 2 0 0 1 2 2v.95" />
    <path d="M12.264 13.752 17 16.5l4.737-2.748" />
    <path d="M12.995 13.014a2 2 0 0 0-.995 1.73v3.516a2 2 0 0 0 .996 1.73l3 1.74a2 2 0 0 0 2.008 0l3-1.74A2 2 0 0 0 22 18.26v-3.517a2 2 0 0 0-.995-1.73l-3-1.742a2 2 0 0 0-1.892-.064z" />
    <path d="M17 16.5V22" />
  </Svg>
);
// LibraryBigIcon: books on a shelf, what was made: the library (21/12,
// Antonio; lucide library-big)
export const LibraryBigIcon = (p: P) => (
  <Svg {...p}>
    <rect width="8" height="18" x="3" y="3" rx="1" />
    <path d="M7 3v18" />
    <path d="M20.4 18.9c.2.5-.1 1.1-.6 1.3l-1.9.7c-.5.2-1.1-.1-1.3-.6L11.1 5.1c-.2-.5.1-1.1.6-1.3l1.9-.7c.5-.2 1.1.1 1.3.6Z" />
  </Svg>
);
export const AlertIcon = (p: P) => (
  <Svg {...p}>
    <circle cx="12" cy="12" r="10" />
    <path d="M12 8v4" />
    <path d="M12 16h.01" />
  </Svg>
);

// BadgeCheckIcon: an extension's author we know (lucide's badge-check)
export const BadgeCheckIcon = (p: P) => (
  <Svg {...p}>
    <path d="M3.85 8.62a4 4 0 0 1 4.78-4.77 4 4 0 0 1 6.74 0 4 4 0 0 1 4.78 4.78 4 4 0 0 1 0 6.74 4 4 0 0 1-4.77 4.78 4 4 0 0 1-6.75 0 4 4 0 0 1-4.78-4.77 4 4 0 0 1 0-6.76" />
    <path d="m16 9-5.5 5.5L8 12" />
  </Svg>
);
export const CircleCheckIcon = (p: P) => (
  <Svg {...p}>
    <circle cx="12" cy="12" r="10" />
    <path d="m9 12 2 2 4-4" />
  </Svg>
);

// a field refused (a name taken): a ringed ×
export const CircleXIcon = (p: P) => (
  <Svg {...p}>
    <circle cx="12" cy="12" r="10" />
    <path d="m15 9-6 6M9 9l6 6" />
  </Svg>
);

// the marks of a task list: to do, going on (turning while the run goes),
// done (CircleCheckIcon)
export const CircleIcon = (p: P) => (
  <Svg {...p}>
    <circle cx="12" cy="12" r="10" />
  </Svg>
);
export const CircleDotIcon = (p: P) => (
  <Svg {...p}>
    <circle cx="12" cy="12" r="10" />
    <circle cx="12" cy="12" r="1" />
  </Svg>
);
export const LoaderIcon = (p: P) => (
  <Svg {...p}>
    <path d="M21 12a9 9 0 1 1-6.219-8.56" />
  </Svg>
);

export const InfoIcon = (p: P) => (
  <Svg {...p}>
    <circle cx="12" cy="12" r="10" />
    <path d="M12 16v-4" />
    <path d="M12 8h.01" />
  </Svg>
);

// The Ringil mark (ringil-tech.svg): a filled disc with an eight-pointed
// star. The disc takes the text colour and the star the page colour, so the
// mark is black on light and white on dark.
export function Logo({ size = 24 }: P) {
  return (
    <svg
      className="logo"
      width={size}
      height={size}
      viewBox="0 0 500 500"
      aria-hidden="true"
      focusable="false"
    >
      <circle cx="250" cy="250" r="235" fill="currentColor" />
      <g fill="var(--bg)">
        <polygon points="250,55 266,215 250,250 234,215" />
        <polygon points="250,445 266,285 250,250 234,285" />
        <polygon points="55,250 215,234 250,250 215,266" />
        <polygon points="445,250 285,234 250,250 285,266" />
        <polygon points="363,137 278,228 250,250 268,214" />
        <polygon points="363,363 268,286 250,250 278,272" />
        <polygon points="137,363 222,272 250,250 232,286" />
        <polygon points="137,137 232,214 250,250 222,228" />
        <circle cx="250" cy="250" r="6" />
      </g>
    </svg>
  );
}
export const VideoIcon = (p: P) => (
  <Svg {...p}>
    <path d="m16 13 5.223 3.482a.5.5 0 0 0 .777-.416V7.87a.5.5 0 0 0-.752-.432L16 10.5" />
    <rect x="2" y="6" width="14" height="12" rx="2" />
  </Svg>
);
export const MusicIcon = (p: P) => (
  <Svg {...p}>
    <path d="M9 18V5l12-2v13" />
    <circle cx="6" cy="18" r="3" />
    <circle cx="18" cy="16" r="3" />
  </Svg>
);
// UnlinkIcon: a project taken off, its files kept (lucide's unlink)
export const UnlinkIcon = (p: P) => (
  <Svg {...p}>
    <path d="m18.84 12.25 1.72-1.71h-.02a5.004 5.004 0 0 0-.12-7.07 5.006 5.006 0 0 0-6.95 0l-1.72 1.71" />
    <path d="m5.17 11.75-1.71 1.71a5.004 5.004 0 0 0 .12 7.07 5.006 5.006 0 0 0 6.95 0l1.71-1.71" />
    <path d="M8 2v3" />
    <path d="M2 8h3" />
    <path d="M16 19v3" />
    <path d="M19 16h3" />
  </Svg>
);
export const LinkIcon = (p: P) => (
  <Svg {...p}>
    <path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" />
    <path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />
  </Svg>
);
export const GripIcon = (p: P) => (
  <Svg {...p}>
    <circle cx="9" cy="5" r="1" />
    <circle cx="9" cy="12" r="1" />
    <circle cx="9" cy="19" r="1" />
    <circle cx="15" cy="5" r="1" />
    <circle cx="15" cy="12" r="1" />
    <circle cx="15" cy="19" r="1" />
  </Svg>
);
export const TrashIcon = (p: P) => (
  <Svg {...p}>
    <path d="M3 6h18" />
    <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6" />
    <path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
  </Svg>
);
export const GitBranchIcon = (p: P) => (
  <Svg {...p}>
    <line x1="6" x2="6" y1="3" y2="15" />
    <circle cx="18" cy="6" r="3" />
    <circle cx="6" cy="18" r="3" />
    <path d="M18 9a9 9 0 0 1-9 9" />
  </Svg>
);
export const RotateCcwIcon = (p: P) => (
  <Svg {...p}>
    <path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8" />
    <path d="M3 3v5h5" />
  </Svg>
);
export const RefreshIcon = (p: P) => (
  <Svg {...p}>
    <path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8" />
    <path d="M21 3v5h-5" />
    <path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16" />
    <path d="M8 16H3v5" />
  </Svg>
);

// The capabilities' icons: what a model reads (text, images, video, PDF),
// finds (the web), makes (images, video, audio), hears and says, and
// embeds. Their names are for the tooltip and screen readers only.
const TextCap = (p: P) => (
  <Svg {...p}>
    <path d="M12 4v16" />
    <path d="M4 7V5a1 1 0 0 1 1-1h14a1 1 0 0 1 1 1v2" />
    <path d="M9 20h6" />
  </Svg>
);
const ImagesCap = EyeIcon;
const VideoCap = VideoIcon;
// AudioCap: hears sounds (lucide's ear)
const AudioCap = (p: P) => (
  <Svg {...p}>
    <path d="M6 8.5a6.5 6.5 0 1 1 13 0c0 6-6 6-6 10a3.5 3.5 0 1 1-7 0" />
    <path d="M15 8.5a2.5 2.5 0 0 0-5 0v1a2 2 0 1 1 0 4" />
  </Svg>
);
const PdfCap = FileIcon;
const WebCap = GlobeIcon;
const ImageGenCap = (p: P) => (
  <Svg {...p}>
    <path d="M16 5h6" />
    <path d="M19 2v6" />
    <path d="M21 11.5V19a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h7.5" />
    <path d="m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21" />
    <circle cx="9" cy="9" r="2" />
  </Svg>
);
const VideoGenCap = (p: P) => (
  <Svg {...p}>
    <path d="M20.2 6 3 11l-.9-2.4c-.3-1.1.3-2.2 1.3-2.5l13.5-4c1.1-.3 2.2.3 2.5 1.3Z" />
    <path d="m6.2 5.3 3.1 3.9" />
    <path d="m12.4 3.4 3.1 4" />
    <path d="M3 11h18v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z" />
  </Svg>
);
const TranscribeCap = MicIcon;
const SpeechCap = SpeakerIcon;
const AudioGenCap = MusicIcon;
const EmbedCap = (p: P) => (
  <Svg {...p}>
    <circle cx="12" cy="12" r="3" />
    <circle cx="19" cy="5" r="2" />
    <circle cx="5" cy="19" r="2" />
    <path d="M10.4 21.9a10 10 0 0 0 9.941-15.416" />
    <path d="M13.5 2.1a10 10 0 0 0-9.841 15.416" />
  </Svg>
);
export const capIcons = {
  text: TextCap,
  images: ImagesCap,
  video: VideoCap,
  audio: AudioCap,
  pdf: PdfCap,
  web_search: WebCap,
  image_gen: ImageGenCap,
  video_gen: VideoGenCap,
  transcribe: TranscribeCap,
  speech: SpeechCap,
  audio_gen: AudioGenCap,
  embed: EmbedCap,
} as const;
export const KeyOffIcon = (p: P) => (
  <Svg {...p}>
    <path d="M2.586 17.414A2 2 0 0 0 2 18.828V21a1 1 0 0 0 1 1h3a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h1a1 1 0 0 0 1-1v-1a1 1 0 0 1 1-1h.172a2 2 0 0 0 1.414-.586l.814-.814a6.5 6.5 0 1 0-4-4z" />
    <path d="m2 2 20 20" />
  </Svg>
);

// ProviderLogo is a model's logo, its family's own (modelLogos.ts: Nano
// Banana's banana, not Google's G), else its provider's (logos.ts); any
// other a plain server (lucide server).
export function ProviderLogo({
  name,
  model,
  size = 18,
}: {
  name?: string;
  // model: the model shown, its id or provider:model
  model?: string;
  size?: number;
}) {
  // its gradients' ids: one per logo drawn, as a page shows a logo often
  // (React's ids hold « » or colons, which url(#…) does not take bare)
  const uid = "logo-" + useId().replace(/[^A-Za-z0-9_-]/g, "");
  if (name === "whispercpp")
    return (
      <span className="provider-logo">
        <SpeakerIcon size={size} />
      </span>
    );
  const logo =
    modelLogos[modelFamily(model)] ?? (name ? logos[name] : undefined);
  if (!logo)
    return (
      <span className="provider-logo">
        <Svg size={size}>
          <rect x="3" y="3" width="18" height="7" rx="2" />
          <rect x="3" y="14" width="18" height="7" rx="2" />
          <path d="M7 6.5h.01M7 17.5h.01" />
        </Svg>
      </span>
    );
  return (
    <span className="provider-logo">
      <svg
        width={size}
        height={size}
        viewBox="0 0 24 24"
        fill="currentColor"
        fillRule={logo.even ? "evenodd" : undefined}
        aria-hidden="true"
        focusable="false"
      >
        {logo.gradients && (
          <defs>
            {logo.gradients.map((g, i) => (
              <linearGradient
                key={i}
                id={`${uid}-${i}`}
                gradientUnits={g.user ? "userSpaceOnUse" : undefined}
                x1={g.x1}
                y1={g.y1}
                x2={g.x2}
                y2={g.y2}
              >
                {g.stops.map((s, j) => (
                  <stop
                    key={j}
                    offset={s.offset ?? 0}
                    stopColor={s.color}
                    stopOpacity={s.opacity}
                  />
                ))}
              </linearGradient>
            ))}
          </defs>
        )}
        {logo.paths.map((p, i) => (
          <path
            key={i}
            d={p.d}
            fill={
              p.gradient === undefined ? p.fill : `url(#${uid}-${p.gradient})`
            }
            fillOpacity={p.opacity}
            fillRule={p.even ? "evenodd" : undefined}
          />
        ))}
      </svg>
    </span>
  );
}

// ProjectIcon is a project's icon by its name, in its colour; a name not
// in the set (none, an older app's) is the light bulb.
export function ProjectIcon({
  name,
  color,
  size,
}: {
  name?: string;
  color?: string;
  size?: number;
}) {
  const node = projectIcons[name ?? ""] ?? projectIcons.lightbulb;
  return (
    <span className={"project-icon pc-" + (color || "default")}>
      <Svg size={size}>
        {node.map(([tag, attrs], i) => {
          const Tag = tag as "path";
          return <Tag key={i} {...attrs} />;
        })}
      </Svg>
    </span>
  );
}

// The document's bar (F3, 16/12): Lucide's undo-2, redo-2, bold, italic,
// table, list, list-ordered, list-checks, list-collapse, text-quote,
// minus, table-of-contents, square-chevron-down, calendar, superscript,
// type, baseline, align-*, separator-horizontal, hash, strikethrough.
export const UndoIcon = (p: P) => (
  <Svg {...p}>
    <path d="M9 14 4 9l5-5" />
    <path d="M4 9h10.5a5.5 5.5 0 0 1 5.5 5.5a5.5 5.5 0 0 1-5.5 5.5H11" />
  </Svg>
);
export const RedoIcon = (p: P) => (
  <Svg {...p}>
    <path d="m15 14 5-5-5-5" />
    <path d="M20 9H9.5A5.5 5.5 0 0 0 4 14.5A5.5 5.5 0 0 0 9.5 20H13" />
  </Svg>
);
export const BoldIcon = (p: P) => (
  <Svg {...p} stroke={2}>
    <path d="M6 12h9a4 4 0 0 1 0 8H7a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1h7a4 4 0 0 1 0 8" />
  </Svg>
);
export const ItalicIcon = (p: P) => (
  <Svg {...p}>
    <path d="M19 4h-9" />
    <path d="M14 20H5" />
    <path d="M15 4 9 20" />
  </Svg>
);
export const TableIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 3v18" />
    <rect width="18" height="18" x="3" y="3" rx="2" />
    <path d="M3 9h18" />
    <path d="M3 15h18" />
  </Svg>
);
export const ListIcon = (p: P) => (
  <Svg {...p}>
    <path d="M3 12h.01" />
    <path d="M3 18h.01" />
    <path d="M3 6h.01" />
    <path d="M8 12h13" />
    <path d="M8 18h13" />
    <path d="M8 6h13" />
  </Svg>
);
export const ListOrderedIcon = (p: P) => (
  <Svg {...p}>
    <path d="M10 12h11" />
    <path d="M10 18h11" />
    <path d="M10 6h11" />
    <path d="M4 10h2" />
    <path d="M4 6h1v4" />
    <path d="M6 18H4c0-1 2-2 2-3s-1-1.5-2-1" />
  </Svg>
);
export const ListChecksIcon = (p: P) => (
  <Svg {...p}>
    <path d="m3 17 2 2 4-4" />
    <path d="m3 7 2 2 4-4" />
    <path d="M13 6h8" />
    <path d="M13 12h8" />
    <path d="M13 18h8" />
  </Svg>
);
export const ListCollapseIcon = (p: P) => (
  <Svg {...p}>
    <path d="m3 10 2.5-2.5L3 5" />
    <path d="m3 19 2.5-2.5L3 14" />
    <path d="M10 6h11" />
    <path d="M10 12h11" />
    <path d="M10 18h11" />
  </Svg>
);
export const QuoteIcon = (p: P) => (
  <Svg {...p}>
    <path d="M17 6H3" />
    <path d="M21 12H8" />
    <path d="M21 18H8" />
    <path d="M3 12v6" />
  </Svg>
);
export const MinusIcon = (p: P) => (
  <Svg {...p}>
    <path d="M5 12h14" />
  </Svg>
);
export const ContentsIcon = (p: P) => (
  <Svg {...p}>
    <path d="M16 12H3" />
    <path d="M16 18H3" />
    <path d="M16 6H3" />
    <path d="M21 12h.01" />
    <path d="M21 18h.01" />
    <path d="M21 6h.01" />
  </Svg>
);
export const DropdownIcon = (p: P) => (
  <Svg {...p}>
    <rect width="18" height="18" x="3" y="3" rx="2" />
    <path d="m16 10-4 4-4-4" />
  </Svg>
);
export const CalendarIcon = (p: P) => (
  <Svg {...p}>
    <path d="M8 2v4" />
    <path d="M16 2v4" />
    <rect width="18" height="18" x="3" y="4" rx="2" />
    <path d="M3 10h18" />
  </Svg>
);
export const FootnoteIcon = (p: P) => (
  <Svg {...p}>
    <path d="m4 19 8-8" />
    <path d="m12 19-8-8" />
    <path d="M20 12h-4c0-1.5.442-2 1.5-2.5S20 8.334 20 7.002c0-.472-.17-.93-.484-1.29a2.105 2.105 0 0 0-2.617-.436c-.42.239-.738.614-.899 1.06" />
  </Svg>
);
export const TypeIcon = (p: P) => (
  <Svg {...p}>
    <path d="M12 4v16" />
    <path d="M4 7V5a1 1 0 0 1 1-1h14a1 1 0 0 1 1 1v2" />
    <path d="M9 20h6" />
  </Svg>
);
export const TextColorIcon = (p: P) => (
  <Svg {...p}>
    <path d="M4 20h16" />
    <path d="m6 16 6-12 6 12" />
    <path d="M8 12h8" />
  </Svg>
);
// A paragraph's style, as Lucide draws them (pilcrow, heading-1…6): the
// face of a document's Styles (17/12, Antonio: known everywhere, the
// bar's room saved; the menu says each in words beside its sign)
export const PilcrowIcon = (p: P) => (
  <Svg {...p}>
    <path d="M13 4v16" />
    <path d="M17 4v16" />
    <path d="M19 4H9.5a4.5 4.5 0 0 0 0 9H13" />
  </Svg>
);
const H = () => (
  <>
    <path d="M4 12h8" />
    <path d="M4 18V6" />
    <path d="M12 18V6" />
  </>
);
export const Heading1Icon = (p: P) => (
  <Svg {...p}>
    <H />
    <path d="m17 12 3-2v8" />
  </Svg>
);
export const Heading2Icon = (p: P) => (
  <Svg {...p}>
    <H />
    <path d="M21 18h-4c0-4 4-3 4-6 0-1.5-2-2.5-4-1" />
  </Svg>
);
export const Heading3Icon = (p: P) => (
  <Svg {...p}>
    <H />
    <path d="M17.5 10.5c1.7-1 3.5 0 3.5 1.5a2 2 0 0 1-2 2" />
    <path d="M17 17.5c2 1.5 4 .3 4-1.5a2 2 0 0 0-2-2" />
  </Svg>
);
export const Heading4Icon = (p: P) => (
  <Svg {...p}>
    <H />
    <path d="M17 10v3a1 1 0 0 0 1 1h3" />
    <path d="M21 10v8" />
  </Svg>
);
export const Heading5Icon = (p: P) => (
  <Svg {...p}>
    <H />
    <path d="M17 13v-3h4" />
    <path d="M17 17.7c.4.2.8.3 1.3.3 1.5 0 2.7-1.1 2.7-2.5S19.8 13 18.3 13H17" />
  </Svg>
);
export const Heading6Icon = (p: P) => (
  <Svg {...p}>
    <H />
    <circle cx="19" cy="16" r="2" />
    <path d="M20 10c-2 2-3 3.5-3 6" />
  </Svg>
);
// LetterIcon: the A of TextColorIcon alone, raised, its line drawn under
// it in the text's colour (DocToolbar's colour, as Docs')
export const LetterIcon = (p: P) => (
  <Svg {...p}>
    <path d="m6 15 6-12 6 12" />
    <path d="M8 11h8" />
  </Svg>
);
// HighlightIcon: Lucide's highlighter; HighlighterIcon the same smaller
// and raised, its line drawn under it in the highlight's colour, as
// LetterIcon's (DocToolbar)
export const HighlightIcon = (p: P) => (
  <Svg {...p}>
    <path d="m9 11-6 6v3h9l3-3" />
    <path d="m22 12-4.6 4.6a2 2 0 0 1-2.8 0l-5.2-5.2a2 2 0 0 1 0-2.8L14 4" />
  </Svg>
);
export const HighlighterIcon = (p: P) => (
  <Svg {...p}>
    <g transform="translate(1.2 -1.6) scale(0.9)" strokeWidth={1.667}>
      <path d="m9 11-6 6v3h9l3-3" />
      <path d="m22 12-4.6 4.6a2 2 0 0 1-2.8 0l-5.2-5.2a2 2 0 0 1 0-2.8L14 4" />
    </g>
  </Svg>
);
export const SuperscriptIcon = (p: P) => (
  <Svg {...p}>
    <path d="m4 19 8-8" />
    <path d="m12 19-8-8" />
    <path d="M20 12h-4c0-1.5.442-2 1.5-2.5S20 8.334 20 7.002c0-.472-.17-.93-.484-1.29a2.105 2.105 0 0 0-2.617-.436c-.42.239-.738.614-.899 1.06" />
  </Svg>
);
export const SubscriptIcon = (p: P) => (
  <Svg {...p}>
    <path d="m4 5 8 8" />
    <path d="m12 5-8 8" />
    <path d="M20 19h-4c0-1.5.44-2 1.5-2.5S20 15.33 20 14c0-.47-.17-.93-.48-1.29a2.11 2.11 0 0 0-2.62-.44c-.42.24-.74.62-.9 1.07" />
  </Svg>
);
export const AlignLeftIcon = (p: P) => (
  <Svg {...p}>
    <path d="M15 12H3" />
    <path d="M17 18H3" />
    <path d="M21 6H3" />
  </Svg>
);
export const AlignCenterIcon = (p: P) => (
  <Svg {...p}>
    <path d="M17 12H7" />
    <path d="M19 18H5" />
    <path d="M21 6H3" />
  </Svg>
);
export const AlignRightIcon = (p: P) => (
  <Svg {...p}>
    <path d="M21 12H9" />
    <path d="M21 18H7" />
    <path d="M21 6H3" />
  </Svg>
);
export const AlignJustifyIcon = (p: P) => (
  <Svg {...p}>
    <path d="M3 12h18" />
    <path d="M3 18h18" />
    <path d="M3 6h18" />
  </Svg>
);
export const PageBreakIcon = (p: P) => (
  <Svg {...p}>
    <path d="m16 16-4 4-4-4" />
    <path d="M3 12h18" />
    <path d="m8 8 4-4 4 4" />
  </Svg>
);
export const HashIcon = (p: P) => (
  <Svg {...p}>
    <path d="M4 9h16" />
    <path d="M4 15h16" />
    <path d="M10 3 8 21" />
    <path d="M16 3l-2 18" />
  </Svg>
);
export const StrikeIcon = (p: P) => (
  <Svg {...p}>
    <path d="M16 4H9a3 3 0 0 0-2.83 4" />
    <path d="M14 12a4 4 0 0 1 0 8H6" />
    <path d="M4 12h16" />
  </Svg>
);
export const UnderlineIcon = (p: P) => (
  <Svg {...p}>
    <path d="M6 4v6a6 6 0 0 0 12 0V4" />
    <path d="M4 20h16" />
  </Svg>
);
// Lucide's link-2: two links apart, as Docs' (17/12, Antonio: not the
// chain's, interlocked)
export const LinkBarIcon = (p: P) => (
  <Svg {...p}>
    <path d="M9 17H7A5 5 0 0 1 7 7h2" />
    <path d="M15 7h2a5 5 0 1 1 0 10h-2" />
    <path d="M8 12h8" />
  </Svg>
);
export const PrinterIcon = (p: P) => (
  <Svg {...p}>
    <path d="M6 18H4a2 2 0 0 1-2-2v-5a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v5a2 2 0 0 1-2 2h-2" />
    <path d="M6 9V3a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v6" />
    <rect x="6" y="14" width="12" height="8" rx="1" />
  </Svg>
);
