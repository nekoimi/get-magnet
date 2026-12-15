import { Toast } from "@base-ui/react/toast";
import { RiCheckboxCircleFill, RiCloseLine } from "@remixicon/react";

const manager = Toast.createToastManager();

export function success(title: string) {
  manager.add({ title });
}

export function Toaster() {
  return (
    <Toast.Provider toastManager={manager} timeout={3000} limit={2}>
      <Notifications />
    </Toast.Provider>
  );
}

function Notifications() {
  const { toasts } = Toast.useToastManager();
  return (
    <Toast.Portal>
      <Toast.Viewport
        aria-label="操作提示"
        className="fixed top-4 inset-x-4 z-[70] flex flex-col items-center gap-2 pointer-events-none"
      >
        {toasts.map((toast) => (
          <Toast.Root
            key={toast.id}
            toast={toast}
            className="pointer-events-auto flex items-center gap-3 max-w-full sm:max-w-md border bg-popover shadow-lg py-2 pl-4 pr-2 data-limited:hidden transition-opacity data-starting-style:opacity-0 data-ending-style:opacity-0"
          >
            <RiCheckboxCircleFill
              className="size-5 shrink-0 text-success"
              aria-hidden
            />
            <Toast.Title className="truncate text-sm font-medium" />
            <Toast.Close
              aria-label="关闭提示"
              className="grid size-8 shrink-0 place-items-center text-muted-foreground hover:bg-muted hover:text-foreground"
            >
              <RiCloseLine size={18} aria-hidden />
            </Toast.Close>
          </Toast.Root>
        ))}
      </Toast.Viewport>
    </Toast.Portal>
  );
}
