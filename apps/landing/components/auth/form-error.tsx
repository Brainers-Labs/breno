import { CrossMark } from "@/components/ui/icons";

/**
 * Form-level failure.
 *
 * Monochrome rules out the usual red banner, so failure uses the system's
 * loudest available treatment — the inverted chip — plus the ✕ mark. It is
 * role="alert" so the message is announced rather than only shown, which is
 * what keeps a colour-free error state accessible.
 */
export function FormError({ message }: { message: string }) {
  return (
    <div
      role="alert"
      className="flex items-start gap-3 rounded-sm bg-inverted px-4 py-3 text-on-inverted"
    >
      <span className="mt-0.5 shrink-0" aria-hidden="true">
        <CrossMark size={14} />
      </span>
      <p className="text-[0.875rem] font-medium leading-relaxed">{message}</p>
    </div>
  );
}
