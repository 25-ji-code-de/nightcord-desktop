// Spacing rules adapted from pangu.js 7.2.0 (Vinta, MIT).
// Reference: nightcord-work main@336554a/pangu.js. See licenses/pangu.txt.
package desktop

import "regexp"

const panguCJK = "⺀-⻿⼀-⿟぀-ゟ゠-ヺー-ヿ㄀-ㄯ㈀-㋿㐀-䶿一-鿿豈-﫿"

var (
	panguCJKPunctuation    = panguRule{regexp.MustCompile("([" + panguCJK + "])([!;,\\?:]+)"), "$1$2 ", panguNextCJKOrANS}
	panguANSPunctuation    = panguRule{regexp.MustCompile("([A-Za-z0-9])([!;,\\?]+)([" + panguCJK + "])"), "$1$2 $3", nil}
	panguCJKTilde          = panguRule{regexp.MustCompile("([" + panguCJK + "])(~+)"), "$1$2 ", panguNextCJKOrANS}
	panguTildeEquals       = panguRule{regexp.MustCompile("([" + panguCJK + "])(~=)"), "$1 $2 ", nil}
	panguCJKPeriod         = panguRule{regexp.MustCompile("([" + panguCJK + "])(\\.)"), "$1$2 ", panguNextCJK}
	panguANSPeriod         = panguRule{regexp.MustCompile("([A-Za-z0-9])(\\.)([" + panguCJK + "])"), "$1$2 $3", nil}
	panguANSColon          = panguRule{regexp.MustCompile("([A-Za-z0-9])(:)([" + panguCJK + "])"), "$1$2 $3", nil}
	panguEllipsis          = panguRule{regexp.MustCompile("([\\.]{2,}|…)([" + panguCJK + "])"), "$1 $2", nil}
	panguWideColon         = panguRule{regexp.MustCompile("([" + panguCJK + "])\\:([A-Z0-9\\(\\)])"), "$1：$2", nil}
	panguCJKQuote          = panguRule{regexp.MustCompile("([" + panguCJK + "])([`\"״])"), "$1 $2", nil}
	panguQuoteCJK          = panguRule{regexp.MustCompile("([`\"״])([" + panguCJK + "])"), "$1 $2", nil}
	panguQuoteSpaces       = panguRule{regexp.MustCompile("([`\"״]+)[ ]*([^\\n\\r\\x{2028}\\x{2029}]+?)[ ]*([`\"״]+)"), "$1$2$3", nil}
	panguClosingQuoteANS   = panguRule{regexp.MustCompile("([”])([A-Za-z0-9])"), "$1 $2", nil}
	panguCJKQuoteANS       = panguRule{regexp.MustCompile("([" + panguCJK + "])(\")([A-Za-z0-9])"), "$1$2 $3", nil}
	panguCJKSingleQuote    = panguRule{regexp.MustCompile("([" + panguCJK + "])('[^s])"), "$1 $2", nil}
	panguSingleQuoteCJK    = panguRule{regexp.MustCompile("(')([" + panguCJK + "])"), "$1 $2", nil}
	panguPossessive        = panguRule{regexp.MustCompile("([A-Za-z0-9" + panguCJK + "])( )('s)"), "$1's", nil}
	panguPairedHash        = panguRule{regexp.MustCompile("([" + panguCJK + "])(#)([" + panguCJK + "]+)(#)([" + panguCJK + "])"), "$1 $2$3$4 $5", nil}
	panguCJKHash           = panguRule{regexp.MustCompile("([" + panguCJK + "])(#([^ ]))"), "$1 $2", nil}
	panguHashCJK           = panguRule{regexp.MustCompile("(([^ ])#)([" + panguCJK + "])"), "$1 $3", nil}
	panguCJKOperator       = panguRule{regexp.MustCompile("([" + panguCJK + "])([\\+\\*=&\\-])([A-Za-z0-9])"), "$1 $2 $3", nil}
	panguOperatorCJK       = panguRule{regexp.MustCompile("([A-Za-z0-9])([\\+\\*=&\\-])([" + panguCJK + "])"), "$1 $2 $3", nil}
	panguANSOperator       = panguRule{regexp.MustCompile("([A-Za-z0-9])([\\+\\*=&])([A-Za-z0-9])"), "$1 $2 $3", nil}
	panguCJKSlash          = panguRule{regexp.MustCompile("([" + panguCJK + "])([/])([" + panguCJK + "])"), "$1 $2 $3", nil}
	panguCJKANSSlash       = panguRule{regexp.MustCompile("([" + panguCJK + "])([/])([A-Za-z0-9])"), "$1 $2 $3", nil}
	panguANSCJKSlash       = panguRule{regexp.MustCompile("([A-Za-z0-9])([/])([" + panguCJK + "])"), "$1 $2 $3", nil}
	panguANSSlash          = panguRule{regexp.MustCompile("([A-Za-z0-9])([/])([A-Za-z0-9])"), "$1 $2 $3", nil}
	panguLetterOperatorCJK = panguRule{regexp.MustCompile("\\b([A-Za-z])([\\+\\-\\*])([" + panguCJK + "])"), "$1$2 $3", nil}
	panguCJKLessANS        = panguRule{regexp.MustCompile("([" + panguCJK + "])(<)([A-Za-z0-9])"), "$1 $2 $3", nil}
	panguANSLessCJK        = panguRule{regexp.MustCompile("([A-Za-z0-9])(<)([" + panguCJK + "])"), "$1 $2 $3", nil}
	panguCJKGreaterANS     = panguRule{regexp.MustCompile("([" + panguCJK + "])(>)([A-Za-z0-9])"), "$1 $2 $3", nil}
	panguANSGreaterCJK     = panguRule{regexp.MustCompile("([A-Za-z0-9])(>)([" + panguCJK + "])"), "$1 $2 $3", nil}
	panguANSLessANS        = panguRule{regexp.MustCompile("([A-Za-z0-9])(<)([A-Za-z0-9])"), "$1 $2 $3", nil}
	panguANSGreaterANS     = panguRule{regexp.MustCompile("([A-Za-z0-9])(>)([A-Za-z0-9])"), "$1 $2 $3", nil}
	panguCJKOpening        = panguRule{regexp.MustCompile("([" + panguCJK + "])([\\(\\[\\{<>“])"), "$1 $2", nil}
	panguClosingCJK        = panguRule{regexp.MustCompile("([\\)\\]\\}<>”])([" + panguCJK + "])"), "$1 $2", nil}
	panguCurlyQuoteLeft    = panguRule{regexp.MustCompile("([A-Za-z0-9" + panguCJK + "])[ ]*([“])([A-Za-z0-9" + panguCJK + "\\-_ ]+)([”])"), "$1 $2$3$4", nil}
	panguCurlyQuoteRight   = panguRule{regexp.MustCompile("([“])([A-Za-z0-9" + panguCJK + "\\-_ ]+)([”])[ ]*([A-Za-z0-9" + panguCJK + "])"), "$1$2$3 $4", nil}
	panguANSOpening        = panguRule{regexp.MustCompile("([A-Za-z0-9])([\\(\\[\\{])"), "$1 $2", panguNotMemberCall}
	panguClosingANS        = panguRule{regexp.MustCompile("([\\)\\]\\}])([A-Za-z0-9])"), "$1 $2", nil}
	panguAbsolutePath      = panguRule{regexp.MustCompile("([" + panguCJK + "])(\\/(?:\\.?(?:home|root|usr|etc|var|opt|tmp|dev|mnt|proc|sys|bin|boot|lib|media|run|sbin|srv|node_modules|path|project|src|dist|test|tests|docs|templates|assets|public|static|config|scripts|tools|build|out|target|your|\\.claude|\\.git|\\.vscode)|\\.(?:[A-Za-z0-9_\\-]+))(?:\\/[A-Za-z0-9_\\-\\.@\\+\\*]+)*)"), "$1 $2", nil}
	panguRelativePath      = panguRule{regexp.MustCompile("([" + panguCJK + "])((?:\\.\\/)?(?:home|root|usr|etc|var|opt|tmp|dev|mnt|proc|sys|bin|boot|lib|media|run|sbin|srv|node_modules|path|project|src|dist|test|tests|docs|templates|assets|public|static|config|scripts|tools|build|out|target|your|\\.claude|\\.git|\\.vscode)(?:\\/[A-Za-z0-9_\\-\\.@\\+\\*]+)+)"), "$1 $2", nil}
	panguWindowsPath       = panguRule{regexp.MustCompile("([" + panguCJK + "])([A-Z]:\\\\(?:[A-Za-z0-9_\\-\\. ]+\\\\?)+)"), "$1 $2", nil}
	panguAbsolutePathCJK   = panguRule{regexp.MustCompile("(\\/(?:\\.?(?:home|root|usr|etc|var|opt|tmp|dev|mnt|proc|sys|bin|boot|lib|media|run|sbin|srv|node_modules|path|project|src|dist|test|tests|docs|templates|assets|public|static|config|scripts|tools|build|out|target|your|\\.claude|\\.git|\\.vscode)|\\.(?:[A-Za-z0-9_\\-]+))(?:\\/[A-Za-z0-9_\\-\\.@\\+\\*]+)*\\/)([" + panguCJK + "])"), "$1 $2", nil}
	panguRelativePathCJK   = panguRule{regexp.MustCompile("((?:\\.\\/)?(?:home|root|usr|etc|var|opt|tmp|dev|mnt|proc|sys|bin|boot|lib|media|run|sbin|srv|node_modules|path|project|src|dist|test|tests|docs|templates|assets|public|static|config|scripts|tools|build|out|target|your|\\.claude|\\.git|\\.vscode)(?:\\/[A-Za-z0-9_\\-\\.@\\+\\*]+)+\\/)([" + panguCJK + "])"), "$1 $2", nil}
	panguCJKANS            = panguRule{regexp.MustCompile("([" + panguCJK + "])([A-Za-zͰ-Ͽ0-9@\\$%\\^&\\*\\-\\+\\\\=¡-ÿ⅐-↏✀—➿])"), "$1 $2", nil}
	panguANSCJK            = panguRule{regexp.MustCompile("([A-Za-zͰ-Ͽ0-9\\$%\\^&\\*\\-\\+\\\\=¡-ÿ⅐-↏✀—➿])([" + panguCJK + "])"), "$1 $2", nil}
	panguPercentLetter     = panguRule{regexp.MustCompile("(%)([A-Za-z])"), "$1 $2", nil}
	panguMiddleDot         = panguRule{regexp.MustCompile("([ ]*)([·•‧])([ ]*)"), "・", nil}
)

var panguFilePathPattern = regexp.MustCompile("(\\/(?:\\.?(?:home|root|usr|etc|var|opt|tmp|dev|mnt|proc|sys|bin|boot|lib|media|run|sbin|srv|node_modules|path|project|src|dist|test|tests|docs|templates|assets|public|static|config|scripts|tools|build|out|target|your|\\.claude|\\.git|\\.vscode)|\\.(?:[A-Za-z0-9_\\-]+))(?:\\/[A-Za-z0-9_\\-\\.@\\+\\*]+)*|(?:\\.\\/)?(?:home|root|usr|etc|var|opt|tmp|dev|mnt|proc|sys|bin|boot|lib|media|run|sbin|srv|node_modules|path|project|src|dist|test|tests|docs|templates|assets|public|static|config|scripts|tools|build|out|target|your|\\.claude|\\.git|\\.vscode)(?:\\/[A-Za-z0-9_\\-\\.@\\+\\*]+)+)")
