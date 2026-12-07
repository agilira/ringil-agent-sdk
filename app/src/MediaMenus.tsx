import { useEffect, useState, type ReactNode } from "react";
import { api, settingsChanged } from "./api";
import { useI18n, type Key } from "./i18n";
import { Picker, type Choice } from "./AgentPicker";
import {
  ChartIcon,
  FileTextIcon,
  FilmIcon,
  ImageIcon,
  MessageIcon,
  MusicIcon,
  PenLineIcon,
  ProviderLogo,
  VideoIcon,
} from "./icons";

// Media is the chat's choice of a model for each kind of generation
// (Labels.Media): a kind left out is the list's first.
export type Media = Partial<Record<MediaKind, string>>;
export type MediaKind = "image" | "video" | "audio";

// kinds: each kind of generation and its icon, in the bar's order.
const kinds: { kind: MediaKind; icon: ReactNode; label: Key }[] = [
  { kind: "audio", icon: <MusicIcon size={15} />, label: "audioModel" },
  { kind: "image", icon: <ImageIcon size={15} />, label: "imageModel" },
  { kind: "video", icon: <VideoIcon size={15} />, label: "videoModel" },
];

// works: what the person works on in a chat (Labels.Work), the creative
// mode's: "" anything, the chat's two bubbles.
const works: { value: string; icon: ReactNode; label: Key }[] = [
  { value: "", icon: <MessageIcon size={15} />, label: "workChat" },
  { value: "image", icon: <ImageIcon size={15} />, label: "workImage" },
  {
    value: "illustration",
    icon: <PenLineIcon size={15} />,
    label: "workIllustration",
  },
  { value: "video", icon: <VideoIcon size={15} />, label: "workVideo" },
  { value: "animation", icon: <FilmIcon size={15} />, label: "workAnimation" },
  {
    value: "document",
    icon: <FileTextIcon size={15} />,
    label: "workDocument",
  },
  { value: "dashboard", icon: <ChartIcon size={15} />, label: "workDashboard" },
];

// MediaModel is one of a menu's models (GET /v1/media): the ones the
// agent makes that kind with, in order, the first the default.
export type MediaModel = { ref: string; model: string; logo?: string };

// menuModels is a menu's models and the one shown: the chat's choice, else
// the first; one no longer offered is shown as it is, gone (not
// available), never as another model, which would not be the one used.
export function menuModels(models: MediaModel[], chosen?: string) {
  const gone = !!chosen && !models.some((m) => m.ref === chosen);
  const offered: MediaModel[] = gone
    ? [{ ref: chosen, model: chosen.slice(chosen.indexOf(":") + 1) }, ...models]
    : models;
  const using = offered.find((m) => m.ref === chosen) ?? models[0];
  return { offered, using, gone };
}

// MediaMenus are the top bar's choices at its right (07/12): in the
// creative mode what the person works on, then a model for audio, images
// and video, each the chat's alone (a new chat starts from the list's
// first: Veo chosen for one project does not cost the next), each showing
// the logo of the model in use; a kind no model makes is not there. No
// prices here: what a generation cost is said in the chat.
export function MediaMenus({
  media,
  onMedia,
  work,
  onWork,
  creator,
}: {
  media: Media;
  onMedia: (kind: MediaKind, ref: string) => void;
  work: string;
  onWork: (work: string) => void;
  creator: boolean;
}) {
  const { t } = useI18n();
  // list: each kind's models, as the server makes them (the model shown
  // is the one that makes and costs: never another, audit 07/12)
  const [list, setList] = useState<Record<MediaKind, MediaModel[]>>();
  useEffect(() => {
    let live = true;
    const load = () =>
      api<Record<MediaKind, MediaModel[]>>("/v1/media")
        .then((r) => {
          if (live) setList(r);
        })
        .catch(() => {}); // the last known stays
    load();
    window.addEventListener(settingsChanged, load);
    return () => {
      live = false;
      window.removeEventListener(settingsChanged, load);
    };
  }, []);
  const shownWork = works.find((w) => w.value === work) ?? works[0];
  return (
    <div className="media-menus">
      {creator && (
        <Picker
          className="bar-picker"
          label={shownWork.icon}
          name={t("work") + ": " + t(shownWork.label)}
          menuLabel={t("work")}
          heading={t("work")}
          choices={works.map((w) => ({
            value: w.value,
            title: t(w.label),
            icon: w.icon,
          }))}
          value={work}
          onChange={onWork}
        />
      )}
      {list &&
        kinds.map(({ kind, icon, label }) => {
          const models = list[kind] ?? [];
          if (models.length === 0) return null;
          const { offered, using, gone } = menuModels(models, media[kind]);
          const choices: Choice[] = offered.map((m) => ({
            value: m.ref,
            title: m.model,
            description:
              gone && m.ref === using.ref ? t("modelNotAvailable") : undefined,
            icon: <ProviderLogo name={m.logo} size={16} />,
          }));
          return (
            <Picker
              key={kind}
              className={"bar-picker" + (gone ? " bar-picker-gone" : "")}
              label={
                <span className="bar-picker-label">
                  {icon}
                  <ProviderLogo name={using.logo} size={14} />
                </span>
              }
              name={
                t(label) +
                ": " +
                using.model +
                (gone ? " (" + t("modelNotAvailable") + ")" : "")
              }
              menuLabel={t(label)}
              heading={t(label)}
              choices={choices}
              value={using.ref}
              onChange={(ref) => onMedia(kind, ref)}
            />
          );
        })}
    </div>
  );
}
