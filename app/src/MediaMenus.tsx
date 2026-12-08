import { useEffect, useState } from "react";
import { api, settingsChanged } from "./api";
import { useI18n, type Key } from "./i18n";
import { Picker, type Choice } from "./AgentPicker";
import { ProviderLogo } from "./icons";

// Media is the chat's choice of a model for each kind of generation
// (Labels.Media): a kind left out is the list's first.
export type Media = Partial<Record<MediaKind, string>>;
export type MediaKind = "image" | "video" | "audio";

// kinds: each kind of generation, its menu's name and its list's heading,
// in the bar's order.
const kinds: { kind: MediaKind; name: Key; heading: Key }[] = [
  { kind: "image", name: "menuImage", heading: "imageModel" },
  { kind: "audio", name: "menuMusic", heading: "musicModel" },
  { kind: "video", name: "menuVideo", heading: "videoModel" },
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

// MediaMenus are the top bar's menus at its right (07/12): Image, Music and
// Video, in words, as a desktop app's, each followed by the logo of the
// model in use; each the chat's alone (a new chat starts from the list's
// first: Veo chosen for one project does not cost the next); a kind no
// model makes is not there. No prices here: what a generation cost is
// said in the chat.
export function MediaMenus({
  media,
  onMedia,
}: {
  media: Media;
  onMedia: (kind: MediaKind, ref: string) => void;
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
  return (
    <div className="media-menus">
      {list &&
        kinds.map(({ kind, name, heading }) => {
          const models = list[kind] ?? [];
          if (models.length === 0) return null;
          const { offered, using, gone } = menuModels(models, media[kind]);
          const choices: Choice[] = offered.map((m) => ({
            value: m.ref,
            title: m.model,
            description:
              gone && m.ref === using.ref ? t("modelNotAvailable") : undefined,
            icon: <ProviderLogo name={m.logo} model={m.model} size={20} />,
          }));
          return (
            <Picker
              key={kind}
              className={"bar-picker" + (gone ? " bar-picker-gone" : "")}
              label={
                <span className="bar-picker-label">
                  {t(name)}
                  <ProviderLogo
                    name={using.logo}
                    model={using.model}
                    size={18}
                  />
                </span>
              }
              name={
                t(heading) +
                ": " +
                using.model +
                (gone ? " (" + t("modelNotAvailable") + ")" : "")
              }
              tip={
                using.model + (gone ? " (" + t("modelNotAvailable") + ")" : "")
              }
              menuLabel={t(heading)}
              heading={t(heading)}
              choices={choices}
              value={using.ref}
              onChange={(ref) => onMedia(kind, ref)}
            />
          );
        })}
    </div>
  );
}
