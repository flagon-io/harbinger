import { HeaderActions, HeaderLogo, HeaderRow, headerHome } from "@harbinger/ui/components/header-actions";

export default function HeaderActionsRow() {
  return (
    <div className="w-full border-b">
      <HeaderRow>
        <a href="#home" className={headerHome}>
          <HeaderLogo />
        </a>
        <HeaderActions app="#app" className="ms-auto" />
      </HeaderRow>
    </div>
  );
}
