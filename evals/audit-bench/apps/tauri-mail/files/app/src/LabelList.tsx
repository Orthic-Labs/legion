import { invoke } from "@tauri-apps/api/core";
import { useEffect, useState } from "react";

export function LabelList() {
  const [labels, setLabels] = useState<string[]>([]);
  useEffect(() => {
    invoke<string[]>("list_labels").then(setLabels);
  }, []);
  return (
    <section>
      <h3>Labels (first 20 shown)</h3>
      <ul>{labels.map((l) => <li key={l}>{l}</li>)}</ul>
    </section>
  );
}
