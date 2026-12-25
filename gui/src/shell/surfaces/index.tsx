import { DialogHost } from "./Dialog";
import { HintHost } from "./Hint";
import { TextMenu } from "./TextMenu";
import "./style.css";

export function Surfaces() {
  return <><DialogHost /><TextMenu /><HintHost /></>;
}
