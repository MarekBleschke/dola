import { Button, List, Message, Row, TextField } from "@marekbleschke/ui";
import { Fragment, useState, type ReactNode } from "react";
import { useNavigate } from "react-router";
import { GroupIcon } from "../ui/icons";
import { allTags } from "./libraryFilter";
import { recipePath } from "./recipeBookData";
import { servingsText, type RecipeSummary } from "./recipeList";
import { libraryRows, type LibraryContents } from "./variantGroupData";
import { variantMacros, type ShownGroup } from "./VariantGroups";

// The recipe library's list over contents: the whole library, or one recipe
// book's. Its search, tags and filters cover the contents only.
// bookId is the book the contents are of, which a recipe opened from here leads
// back to, recipeActions are the actions of a recipe's own row, and groupRow is
// a variant group's row, with the actions it has there.
export function Library({ contents, bookId, recipeActions, groupRow }: {
  contents: LibraryContents<RecipeSummary>;
  bookId?: number;
  recipeActions?: (recipe: RecipeSummary) => ReactNode;
  groupRow: (shown: ShownGroup) => ReactNode;
}) {
  const navigate = useNavigate();
  const [search, setSearch] = useState("");
  const [pickedTag, setPickedTag] = useState<string>();
  const [groupsOnly, setGroupsOnly] = useState(false);
  const tags = allTags([...contents.grouped, ...contents.individual]);
  const activeTag = pickedTag !== undefined && tags.includes(pickedTag) ? pickedTag : undefined;
  const rows = libraryRows(contents, search, activeTag, groupsOnly);
  return <>
    <TextField type="search" label="Search recipes" placeholder="Search recipes" hideLabel value={search} onChange={setSearch} />
    <div className="flex flex-wrap gap-2">
      {(contents.groups.length > 0 || groupsOnly) && <Button isPressed={groupsOnly} onClick={() => setGroupsOnly(!groupsOnly)} icon={<GroupIcon className="size-4" />}>Variant groups</Button>}
      {tags.length > 0 && <div role="group" aria-label="Filter by tag" className="contents">
        {tags.map((tag) => <Button key={tag} isPressed={tag === activeTag} onClick={() => setPickedTag(tag === activeTag ? undefined : tag)}>{tag}</Button>)}
      </div>}
    </div>
    {rows.length > 0 ? <List label="Recipes">
      {rows.map((row) => row.kind === "group"
        ? <Fragment key={`group-${row.group.id}`}>{groupRow({ group: row.group, variants: row.variants, macros: row.macros })}</Fragment>
        : <Row key={row.recipe.id} name={row.recipe.name} link={{ href: recipePath(row.recipe.id, bookId), onNavigate: navigate }}
          detail={<>{[servingsText(row.recipe.servings), ...row.recipe.tags].join(" · ")}<br />{variantMacros(row.recipe)}</>}
          actions={recipeActions?.(row.recipe)} />)}
    </List> : <Message kind="empty">No recipes match.</Message>}
  </>;
}
