package onerender

// formSheet is the part of the user-agent look the HTML Standard's rendering
// section leaves to browsers: the sizes, borders, paddings, colours and
// fonts of form controls. The values are those browsers show by default
// (observed in Chrome); it is applied as a user-origin sheet, so author rules
// override it and it overrides the standard's sheet.
const formSheet = `
/* Browsers give sub and sup the line-height of their parent; the standard sheet
   would reset it to normal. */
sub, sup { line-height: inherit; }
/* A marker does not take the text-transform of its list item (CSS Lists 3 section 3.1.2). */
::marker { text-transform: none; font-variant-numeric: tabular-nums; }
::before::marker, ::after::marker { text-transform: none; font-variant-numeric: tabular-nums; }
input, textarea, select, button {
  margin: 0; font: 13.3333px system-ui; letter-spacing: normal; word-spacing: normal;
  line-height: normal; text-transform: none; text-indent: 0; text-shadow: none;
  text-align: start;
}
input {
  color: FieldText; background-color: Field; border: 2px inset light-dark(#767676, #858585);
  padding-block: 1px; padding-inline: 2px; cursor: text; white-space: pre; display: inline-block;
}
input[type=search] { box-sizing: border-box; }
input[type=password] { }
input::placeholder, textarea::placeholder { color: #757575; text-overflow: clip; }
textarea {
  color: FieldText; background-color: Field; border: 1px solid light-dark(#767676, #858585);
  padding: 2px; font-family: monospace; font-size: 13.3333px; cursor: text; white-space: pre-wrap;
  overflow: auto; display: inline-block; resize: both; overflow-wrap: break-word;
}
select {
  color: FieldText; background-color: light-dark(Field, #6b6b6b); border: 1px solid light-dark(#767676, #858585);
  padding: 0; cursor: default; display: inline-block; box-sizing: border-box; white-space: nowrap;
  overflow: clip;
  /* The standard sheet sizes a list box from its size attribute; the list box is sized from its rows here. */
  block-size: auto;
}
select[multiple], select[size]:not([size="0"]):not([size="1"]) { padding: 0; overflow: auto; }
select[multiple][size="1"] { padding: 0; overflow: auto; }
select[size="1"][multiple] { padding: 0; }
option { display: block; padding: 0 2px 1px; min-height: 1.2em; min-inline-size: 0; white-space: pre; gap: 0; align-items: normal; }
select[multiple][size="1"] option, select[multiple][size="1"] optgroup,
select:not([multiple]):not([size]) option, select[size="0"]:not([multiple]) option, select[size="1"]:not([multiple]) option { display: none; }
select:not([multiple]):not([size]) optgroup, select[size="0"]:not([multiple]) optgroup, select[size="1"]:not([multiple]) optgroup { display: none; }
optgroup { display: block; font-weight: bold; }
button, input[type=button], input[type=submit], input[type=reset] {
  color: ButtonText; background-color: ButtonFace; border: 2px outset light-dark(ButtonBorder, #ffffff); padding-block: 1px; padding-inline: 6px;
  cursor: default; text-align: center; box-sizing: border-box; display: inline-block; white-space: pre;
}
button { white-space: normal; }
button:disabled, input[type=button]:disabled, input[type=submit]:disabled, input[type=reset]:disabled {
  color: light-dark(rgba(16,16,16,0.3), rgba(255,255,255,0.3)); background-color: light-dark(rgba(239,239,239,0.3), rgba(59,59,59,0.3));
}
input:disabled, textarea:disabled, select:disabled { color: light-dark(#545454, #aaaaaa); cursor: default; }
input[type=checkbox], input[type=radio] {
  box-sizing: border-box; background-color: initial; border: initial; padding: initial; cursor: default;
  margin: 3px 3px 3px 4px;
}
input[type=radio] { margin: 3px 3px 0 5px; }
input[type=range] {
  background-color: light-dark(transparent, #3b3b3b); border: initial; padding: initial; cursor: default;
  margin: 2px; color: light-dark(#101010, #9d968e); display: inline-flex;
}
input[type=range]::-webkit-slider-runnable-track { display: block; flex: 1; min-inline-size: 0; align-self: center; box-sizing: border-box; }
input[type=range]::-webkit-slider-thumb { display: block; box-sizing: border-box; appearance: auto; }
input[type=image] { border: 0; padding: 0; background: none; }
optgroup > option { padding-left: 20px; }
input[type=hidden] { display: none !important; }
progress, meter {
  box-sizing: border-box; display: inline-block; vertical-align: -0.2em; inline-size: 10em; block-size: 1em;
}
meter { inline-size: 5em; }
fieldset { min-inline-size: min-content; }
legend { padding-inline: 2px; }
:focus-visible { outline-style: auto; outline-width: 1px; outline-color: rgb(16, 16, 16); outline-offset: 0px; }
input[type=checkbox]:focus-visible, input[type=radio]:focus-visible { outline-offset: 2px; }
input[type=range]:focus-visible { outline-offset: 0px; }
`
