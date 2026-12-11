import { Pager } from "@harbinger/ui/components/list-row";

// Under a list, its pages by cursor: back to the newest, and on to older ones while there are.
export default function ListRowPager() {
  return (
    <div className="w-full">
      <Pager base="#security-log" cursor="c_2" next="c_3" />
    </div>
  );
}
