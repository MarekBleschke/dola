import { watchForUpdates } from "./pwaUpdate";

// The first current-plan read must pass through the worker too: otherwise the
// initial page loads before a worker controls it and never populates its cache.
export const serviceWorkerReady: Promise<void> = import.meta.env.PROD && "serviceWorker" in navigator
  ? new Promise<void>((resolve) => {
      const finish = () => {
        clearTimeout(timeout);
        navigator.serviceWorker.removeEventListener("controllerchange", controlled);
        resolve();
      };
      const controlled = () => {
        if (navigator.serviceWorker.controller) finish();
      };
      // Reading from the server still works if registration is unavailable.
      const timeout = setTimeout(finish, 5000);
      navigator.serviceWorker.addEventListener("controllerchange", controlled);
      const registration = navigator.serviceWorker.register("/sw.js");
      registration.then(controlled).catch(finish);
      watchForUpdates({ serviceWorker: navigator.serviceWorker, registration, reload: () => location.reload() });
    })
  : Promise.resolve();
