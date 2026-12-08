lib: file:
map (id:
    lib.getLicenseFromSpdxIdOr id {
      spdxId = id;
      fullName = id;
      free = true;
    })
(lib.unique (lib.filter (token: token != "AND" && token != "OR")
    (lib.splitString " " (lib.replaceStrings ["(" ")"] ["" ""] (lib.fileContents file)))))
