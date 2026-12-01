import { useEffect, useRef, type ReactNode, type RefObject } from "react";

export const MAIN_BUTTON =
  "w-full rounded-xl bg-gradient-to-b from-brass to-brass-deep py-3.5 text-lg font-bold text-ink transition hover:brightness-110 disabled:opacity-50";
export const OTHER_BUTTON = "w-full rounded-xl border border-edge py-3 font-medium text-dust transition hover:text-chalk disabled:opacity-50";

export const modalOpen = (): boolean => document.querySelector("dialog[open]") !== null;

interface Props {
  title: string;
  onCancel?: () => void;
  focus?: RefObject<HTMLElement | null>;
  children: ReactNode;
}

export function Modal({ title, onCancel, focus, children }: Props) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    // Any web page can open an invite, so don't let Enter press a button by accident.
    (focus?.current ?? dialog).focus();
    return () => dialog.close();
  }, []);

  return (
    <dialog
      ref={ref}
      tabIndex={-1}
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault();
        onCancel?.();
      }}
      onClose={() => {
        const dialog = ref.current;
        // Browsers can close a dialog even after preventDefault.
        if (!dialog || dialog.open) return;
        if (onCancel) onCancel();
        else dialog.showModal();
      }}
      className="m-auto max-h-[90dvh] w-[min(24rem,calc(100vw-2rem))] space-y-5 overflow-y-auto rounded-2xl border border-edge bg-panel p-6 text-center text-chalk shadow-[0_16px_60px_rgba(0,0,0,0.7)] outline-none backdrop:bg-black/75"
    >
      <h2 className="text-xl font-bold">{title}</h2>
      {children}
    </dialog>
  );
}
