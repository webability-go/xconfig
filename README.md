[![GoDoc](https://godoc.org/github.com/webability-go/xconfig?status.png)](https://godoc.org/github.com/webability-go/xconfig)

XConfig for GO v1
=============================

Package xconfig loads a configuration file similar to a .ini file, but with some important improvements:
- The xconfig recognize bool, int, float and Strings, and also collections of values and hierarchical nested sub-config sets.
- The xconfig is compatible with XDataset to inject and use in templates, database records, etc.
- You can load more than one file in merge mode or replacing mode in the same config object.
- You can set and get parameters at any time.
- You can load the config object based on a file, but also on a string and another object; this way you can serialize, unserialize, transfer by any stream, save or load on database the object, etc.
- You can also save back the config string with all its comments.

Manuals are available on godoc.org [![GoDoc](https://godoc.org/github.com/webability-go/xconfig?status.png)](https://godoc.org/github.com/webability-go/xconfig)


TO DO:
======
- Add Time ? Other types of int32, int64, float32, runes etc ?
- Add a flag when it's a multiple load to warn a "save"
- Add error control con Get* for type conversions (if the type is different as expected)

Version Changes Control
=======================

v0.5.2 - 2026-12-04
-----------------------
* BEHAVIOR CHANGES (check them before upgrading from v0.5.1):
  - LoadFile, MergeFile and SaveFile accept again paths with ".." (relative paths to parent directories), as v0.4.3 did. Configuration files are local and trusted; validating a path built from external input is the caller's responsibility.
  - Errors are not discarded anymore: a type conflict inside a sub-configuration (a.b=1 then a.b=true), a value after a sub-configuration with the same key (a.b=1 then a=5), an invalid key (.a=1, a..b=1) or a value that cannot be combined during a Load/Merge now make Load*/Merge* return an error with the line number. Set, which cannot return an error, writes it to the standard log.
  - Load into a non-empty config integrates sub-configurations leaf by leaf: loading "db.port=2" replaces db.port and keeps db.host (before, the whole "db" sub-configuration was replaced).
  - Only finite decimal numbers are inferred as float64: nan, inf, infinity (any case) and hexadecimal floats are now strings (name=Nan was stored as NaN).
  - Floats are written with a decimal point (ratio=1.0 instead of ratio=1), so they are read back as float64 and not as int.
  - Values put with Set have the default assignment: when that config is the source of MergeXConfig, they are added like any other value (before they always replaced).
  - Set/Add reject keys that cannot be written back to a file (empty, empty dotted segment, containing '=' or a line break, a segment starting with '#' or ';', ending with ':' or '+'), strings containing a line break (they injected new entries in the saved file) and non-finite floats.
* Fixes:
  - "a=5" followed by "a.b=1" (in a file or with Set) does not panic anymore, it is an error.
  - Load*/Merge* into a non-empty config keep the order of the source (it was the random order of a Go map, so SaveFile produced a different file each time) and keep the comments of the source.
  - LoadXConfig/MergeXConfig work on a deep copy of the source: the destination never shares arrays or sub-configurations with it, the source is read under its lock, and a config can be merged into itself.
  - Get*, Del and GetConfig accept dotted paths, like Set and Add.
  - Every sub-configuration is locked when it is modified or read through its parent, so the *XConfig returned by GetConfig can be used concurrently.
  - The getters return copies of the stored arrays.
  - The zero value XConfig{} is usable (the maps are created on the first write).
  - The := and += operators are read just before the first '=' only (a+=b:=c adds "b:=c" to a); indented comment lines stay comments.
  - An emptied sub-configuration does not write an empty line anymore.
- go.mod: xcore v2.5.0.
- TestSaveFilePermissions is skipped on Windows (no unix permission bits); new regression tests for all the above.

v0.5.1 - 2026-07-08
-----------------------
- Updgrade of libraries in go.mod/go.sum to avoid error into golang.org/x/text v < 0-3-8  and others


v0.5.0 - 2026-05-27
-----------------------
- Big security and corrections update
- Documentation enhanced directly into the code for pkg.go.dev
- SaveFile now user 0644 correct unix mask
- ioutil deprecated, now uses io and os
- Verify safe paths with reading/writing files
- The code is now thread-safe and racing safe
- Operators := and += are finally implemented as they must work
- Del operation is now safe and does not break anymore the configuration variables
- helper functions added, add, parsemap enhanced because of some errors
- Clone is now really cloning (deep clone of sub configs and arrays)
- Set now parse keys with dots, like Get
- buildLevel preserve the " for strings that are not obvious strings
- String and buildleve does not panic anymore in case of empty lines and empty keys
- Remove AnalyzeKey that is never used
- Remove multithread property that is never used

v0.4.3 - 2021-11-16
-----------------------
- Documentation revised and added with Marshal and SaveFile Functions
- Bug corrected in Marshal, sometimes an empty line was ignored by the reconstruction of the string

v0.4.2 - 2020-03-30
-----------------------
- Pointers to self structure changed (c.Parameters instead of (*c).Parameters)
- Del/Set/Add function now work correctly and do not duplicate entries if not merged (Add)

v0.4.1 - 2020-03-29
-----------------------
- Marshal and SaveFile implemented to generate original string of XConfig file and save it to a file.
- example directory removed. The examples are implicitly into documentation and tests.

v0.4.0 - 2020-03-29
-----------------------
- Modulatization (go mod init) and use of xcore/v2
- Documentation finished
- Comments into code, corrections to meet golint standards
- String modified to order printed lines and get a uniform result if the XConfig contains the same data
- Tests implemented to verify official defined specs

v0.3.0 - 2020-02-11
-----------------------
- Documentation enhanced, Configuration Syntax Reference added
- Licence and Tests Added

v0.2.1 - 2020-02-10
-----------------------
- Documentation enhanced
- Bug corrected on String and GoString()

v0.2.0 - 2020-02-10
-----------------------
- Modification to XConfig to meet xcore v1.0.0 (.String and .GoString functions added, .Stringify function removed)

v0.1.0 - 2019-12-06
-----------------------
- Code formated before sending to github (gofmt -s)

v0.0.9 - 2019-07-12
-----------------------
- Incode println removed

v0.0.8 - 2019-06-25
-----------------------
- Added Clone functions to meet xcore.XDatasetDef definition

v0.0.7 - 2019-03-06
-----------------------
- Added functions of Time to get time data.

v0.0.6 - 2019-02-05
-----------------------
- Added conversion between types con Get* functions

v0.0.5 - 2019-01-06
-----------------------
- XConfig object aligned with XDataset with missing set of functions
- XConfig csn now be injected into an XTemplate

V0.0.4 - 2018-12-21
-----------------------
- Added GetString, GetInt, GetBool and GetFloat to directly get the known value type (and do not have to convert types)
- Error corrected on Set (type float added)

V0.0.3 - 2018-12-05
-----------------------
> Branch "late-night" added to github
- Added support for sub-XConfig with entry1.entry2.entry3=xxx

V0.0.2 - 2018-11-27
-----------------------
- Added support for strings starting with "
- Added support for array of booleans
- Added support for float parameters
- Work for a full normal load of a file, suporting also repeated parameters (array of parameters)
- VERSION constant added
- XConfig.Get function implemented for basic parameters (without + or :)

V0.0.1 - 2018-11-14
-----------------------
- First commit, only work to load basic parameters
