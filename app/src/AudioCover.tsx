import { useState } from "react";
import { useI18n } from "./i18n";
import { coverClass, length, tone } from "./cover";
import { Disc, Glyph, usePlayback, Wave } from "./player";

// AudioCover is a sound in the gallery (12/12, Antonio's design): a
// square cover drawn for it, dark, like a record's: the wavy disc with
// the play in its hole, the title, a wave and the length. The whole tile
// plays it and stops it, the wave is a seek; it plays where it is, never
// on the whole screen.
export function AudioCover({
  id,
  title,
  src,
  duration,
  color,
}: {
  id: string;
  title: string;
  src: string;
  duration?: number;
  // color: the one a person gave it, else its own (12/12)
  color?: string;
}) {
  const { t } = useI18n();
  const [audio, setAudio] = useState<HTMLAudioElement | null>(null);
  const play = usePlayback(audio, duration);
  const [over, setOver] = useState(false);
  return (
    <div
      className={`audio-cover dark-tones ${coverClass(id, color)}`}
      onPointerEnter={() => setOver(true)}
      onPointerLeave={() => setOver(false)}
    >
      <button
        type="button"
        className="audio-cover-toggle"
        aria-label={`${t(play.on ? "pauseSound" : "playSound")}: ${title}`}
        title={t(play.on ? "pauseSound" : "playSound")}
        onClick={play.toggle}
      />
      <Disc
        id={id}
        glyph={play.on ? "pause" : "play"}
        moving={over || play.on}
        className="audio-cover-disc"
      />
      <span className="audio-cover-title">{title}</span>
      <Wave
        id={id}
        n={36}
        play={play}
        label={`${t("soundPosition")}: ${title}`}
      />
      <span className="audio-cover-time">
        <span>{play.at > 0 || play.on ? length(play.at) || "0:00" : ""}</span>
        <span>{length(play.total)}</span>
      </span>
      <audio ref={setAudio} src={src} preload="none" />
    </div>
  );
}

// AudioRow is a sound in the chat (12/12, Antonio's reference): low and
// wide, not to take the text's place. Its small cover on the left (the
// disc with a note: a sound at a glance, one play only), on the right
// the play, its kind and length, its title, and a wave across with its
// reflection, a seek. Its ⋯ is its container's (MadeMedia).
export function AudioRow({
  id,
  title,
  src,
  duration,
}: {
  id: string;
  title: string;
  src: string;
  duration?: number;
}) {
  const { t } = useI18n();
  const [audio, setAudio] = useState<HTMLAudioElement | null>(null);
  const play = usePlayback(audio, duration);
  const [over, setOver] = useState(false);
  const kind = `kind-${tone(id)}`;
  const time =
    play.at > 0 || play.on
      ? `${length(play.at) || "0:00"} / ${length(play.total)}`
      : length(play.total);
  return (
    <div
      className={`audio-row ${kind}`}
      onPointerEnter={() => setOver(true)}
      onPointerLeave={() => setOver(false)}
    >
      <span className={`audio-row-art dark-tones ${kind}`}>
        <Disc id={id} glyph="note" moving={over || play.on} />
      </span>
      <span className="audio-row-body">
        <span className="audio-row-head">
          <button
            type="button"
            className="audio-row-play"
            aria-label={`${t(play.on ? "pauseSound" : "playSound")}: ${title}`}
            title={t(play.on ? "pauseSound" : "playSound")}
            onClick={play.toggle}
          >
            <Glyph kind={play.on ? "pause" : "play"} />
          </button>
          <span className="audio-row-text">
            <span className="audio-row-kind">
              {t("cat_audio")}
              {time && ` · ${time}`}
            </span>
            <span className="audio-row-title">{title}</span>
          </span>
        </span>
        <Wave
          id={id}
          n={96}
          play={play}
          label={`${t("soundPosition")}: ${title}`}
          mirror
        />
      </span>
      <audio ref={setAudio} src={src} preload="none" />
    </div>
  );
}
