import { Button, List, Popup, Row } from "@marekbleschke/ui";
import { displayPLN } from "../amounts/amount";
import type { Snapshot } from "./api";

type Coverage = NonNullable<Snapshot["coverage"]>;

// How much is missing or spare on each account and deposit that skarbonki are kept on.
export function CoveragePopup({ coverage, nameOf, onClose }: {
  coverage: Coverage;
  nameOf: (id: string) => string | undefined;
  onClose: () => void;
}) {
  const names = (ids: string[], separator: string) => ids.map((id) => nameOf(id) ?? "–").join(separator);
  return (
    <Popup title="Pokrycie skarbonek" closeLabel="Zamknij" onClose={onClose} actions={<Button onClick={onClose}>Zamknij</Button>}>
      <p className="text-ui-small text-ui-muted">Saldo kont i lokat po odjęciu skarbonek, które są na nich trzymane.</p>
      <List label="Konta i lokaty">
        {coverage.groups.map(({ holdingIds, skarbonkaIds, availableGrosz, neededGrosz }) => {
          const difference = availableGrosz - neededGrosz;
          return (
            <Row key={holdingIds.join("/")} name={names(holdingIds, " + ")}
              detail={<>
                <span className="block">Saldo {displayPLN(availableGrosz)}</span>
                <span className="block">Skarbonki {displayPLN(neededGrosz)}</span>
              </>}
              value={<span className={`px-1.5 text-ui-body font-semibold tabular-nums ${difference < 0 ? "text-ui-danger" : ""}`}>
                {difference > 0 && "+"}{displayPLN(difference)}
              </span>}
              secondValue={difference < 0 ? "Brakuje" : difference > 0 ? "Bez przypisania" : "Pokryte"}
              notes={skarbonkaIds.length > 0 && names(skarbonkaIds, " · ")} />
          );
        })}
      </List>
      {coverage.groups.some(({ holdingIds }) => holdingIds.length > 1) && (
        <p className="text-ui-small text-ui-muted">Konta połączone znakiem + mają wspólną skarbonkę, więc liczą się razem.</p>
      )}
    </Popup>
  );
}
