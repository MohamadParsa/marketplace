import HelpOutline from "@mui/icons-material/HelpOutline";
import { IconButton, Tooltip } from "@mui/material";
import { useWorkspace } from "./workspace";

export function SectionHelp({ section, label }: { section: string; label: string }) {
  const { surface } = useWorkspace();
  const guide = surface === "seller" ? "seller-guide" : "backoffice-guide";
  return <Tooltip title={label}>
    <IconButton component="a" href={`/guides/${guide}.html#${section}`} target="_blank" rel="noopener" aria-label={label}>
      <HelpOutline />
    </IconButton>
  </Tooltip>;
}
