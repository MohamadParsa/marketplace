import { WorkNavigation } from "../../shared/workspace-layout";
import { useWorkspace } from "../../shared/workspace";

export function HomeContentNav({ current }: { current: "sections" | "layout" | "cache" }) {
  const { role } = useWorkspace();
  return <WorkNavigation label="مدیریت صفحهٔ اصلی چریوا" items={[
    { to: "/home-sections", label: "کتابخانهٔ سکشن‌ها", current: current === "sections" },
    { to: "/home-section-layout", label: "چینش صفحهٔ اصلی", current: current === "layout" },
    ...(role === "super-admin" ? [{ to: "/home-cache", label: "کش صفحهٔ اصلی", current: current === "cache" }] : []),
  ]}/>;
}
