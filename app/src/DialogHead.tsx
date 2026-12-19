import { XIcon } from "./icons";
import { useI18n } from "./i18n";

// DialogHead is a dialog's head: its name at the left, its × at the
// right (a new project, a medium's details, an artifact's: 19/12).
export function DialogHead({
  title,
  disabled,
  onClose,
}: {
  title: string;
  disabled?: boolean;
  onClose: () => void;
}) {
  const { t } = useI18n();
  return (
    <div className="dialog-head">
      <h2>{title}</h2>
      <button
        type="button"
        className="quiet search-close"
        aria-label={t("close")}
        disabled={disabled}
        onClick={onClose}
      >
        <XIcon size={18} />
      </button>
    </div>
  );
}
