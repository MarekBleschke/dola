import { useEffect, useState, type ReactNode } from "react";
import { colours, icons, widgets } from "./examples";
import { LookContext } from "./screens";

const switches = {
  theme: { title: "Theme", options: { system: "System", light: "Light", dark: "Dark" } },
  app: { title: "Main colour", options: { ziva: "Ziva", mera: "Mera" } },
};
type Switch = keyof typeof switches;

// Kept in the address, so a look can be reloaded or sent to a phone.
function useSwitch(name: Switch) {
  const { options } = switches[name];
  const [value, setValue] = useState(() => {
    const asked = new URLSearchParams(location.search).get(name);
    return asked && Object.hasOwn(options, asked) ? asked : Object.keys(options)[0];
  });
  useEffect(() => {
    document.documentElement.setAttribute(`data-${name}`, value ?? "");
    const url = new URL(location.href);
    url.searchParams.set(name, value ?? "");
    history.replaceState(null, "", url);
  }, [name, value]);
  return [value, setValue] as const;
}

function Switcher({ name, value, setValue }: { name: Switch; value?: string; setValue: (value: string) => void }) {
  const { title, options } = switches[name];
  return (
    <fieldset className="flex flex-wrap items-center gap-x-4 gap-y-1">
      <legend className="float-left mr-4 text-sm text-ui-muted">{title}</legend>
      {Object.entries(options).map(([id, label]) => (
        <label key={id} className="flex min-h-8 items-center gap-1.5">
          <input type="radio" name={name} checked={value === id} onChange={() => setValue(id)} className="accent-ui-main" />
          {label}
        </label>
      ))}
    </fieldset>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="mt-8">
      <h2 className="mb-3 border-b border-ui-line pb-1 text-lg font-semibold">{title}</h2>
      {children}
    </section>
  );
}

export function Catalogue() {
  const [theme = "", setTheme] = useSwitch("theme");
  const [app = "", setApp] = useSwitch("app");
  return (
    <LookContext value={{ theme, app }}>
      <main className="mx-auto max-w-3xl px-4 py-6">
        <h1 className="mb-3 text-2xl font-bold">Widget catalogue</h1>
        <Switcher name="theme" value={theme} setValue={setTheme} />
        <Switcher name="app" value={app} setValue={setApp} />
        {Object.entries(widgets).map(([name, states]) => (
          <Section key={name} title={name}>
            <dl className="grid gap-4">
              {Object.entries(states).map(([state, example]) => (
                <div key={state} className="grid grid-cols-[minmax(0,1fr)] gap-1.5 sm:grid-cols-[10rem_minmax(0,1fr)] sm:items-center">
                  <dt className="text-sm text-ui-muted">{state}</dt>
                  <dd className="flex min-w-0 flex-wrap items-center gap-2">{example}</dd>
                </div>
              ))}
            </dl>
          </Section>
        ))}
        <Section title="Icons">
          <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            {icons.map(([name, Icon]) => (
              <li key={name} className="flex items-center gap-2 text-sm wrap-anywhere"><Icon size="small" /><Icon /><Icon size="large" />{name}</li>
            ))}
          </ul>
        </Section>
        <Section title="Colours">
          <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            {Object.entries(colours).map(([name, colour]) => (
              <li key={name} className="flex items-center gap-2 text-sm"><span data-colour={name} className={`size-8 rounded border border-ui-line-strong ${colour}`} />{name}</li>
            ))}
          </ul>
        </Section>
      </main>
    </LookContext>
  );
}
