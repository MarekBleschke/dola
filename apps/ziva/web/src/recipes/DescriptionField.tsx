import { Tabs, TextArea } from "@marekbleschke/ui";
import Markdown from "react-markdown";

export function DescriptionField({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  return <Tabs label="Write or preview" tabs={[
    { id: "write", label: "Write", content: <TextArea label="Description" value={value} onChange={onChange} /> },
    { id: "preview", label: "Preview", content: <div className="markdown"><Markdown>{value}</Markdown></div> },
  ]} />;
}
