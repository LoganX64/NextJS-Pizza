import AccountHero from "./account-hero";
import AccountSidebar, { type ActiveSection } from "./account-sidebar";

type AccountShellProps = {
  title: string;
  accent: string;
  subtitle: string;
  active: ActiveSection;
  children: React.ReactNode;
};

/** Shared layout for the account area: hero banner, sidebar and page content. */
const AccountShell = ({
  title,
  accent,
  subtitle,
  active,
  children,
}: AccountShellProps) => (
  <>
    <AccountHero title={title} accent={accent} subtitle={subtitle} />
    <div className="relative isolate bg-background pb-14 sm:pb-20">
      <div className="container relative z-10">
        <div className="grid grid-cols-[minmax(0,1fr)] gap-6 lg:grid-cols-[228px_minmax(0,1fr)] lg:gap-7">
          <div className="relative z-20 pt-6 lg:-mt-28 lg:pt-0">
            <AccountSidebar active={active} />
          </div>
          <div className="min-w-0 pt-6 lg:pt-3">{children}</div>
        </div>
      </div>
    </div>
  </>
);

export default AccountShell;
