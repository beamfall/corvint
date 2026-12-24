// SPDX-License-Identifier: Apache-2.0

package gradlemodules

import (
	"regexp"
	"slices"
	"strings"
)

// The checks in this package look for forms that read a path or name a
// project, and Kotlin can always spell one another way. So a build file
// narrows only when every name it uses is one this reader knows, one the file
// declares itself, or one gradle.knownNames vouches for; any other name
// selects Full (GMS-V0-004). A name belongs in a list below only when it
// reads no path, or when another check here places the path it reads.

// kotlinWords are the words of the language, not names.
var kotlinWords = wordSet(`
	abstract as break by catch class companion const constructor continue crossinline data do else enum
	false final finally for fun get if import in infix init inline inner interface internal is it
	lateinit noinline null object open operator out override package private protected public reified
	return sealed set super suspend tailrec this throw true try typealias val value var vararg when where while`)

// pathNames read or form a path. The read checks place each of them, so they
// need a receiver or an argument those checks can see.
var pathNames = wordSet(`
	asFile asFileTree asText copyRecursively copyTo dir directories directory exists file fileProvider files
	fileTree from inputStream into isDirectory isFile layout listFiles load parentFile parse projectDir
	projectDirectory readBytes readLines readText relativeTo resolve resolveSibling rootDir rootDirectory
	settingsDir settingsDirectory setSrcDirs srcDir srcDirs srcFile text uri walk walkBottomUp walkTopDown
	File Path Paths FileInputStream FileReader JsonSlurper Properties RandomAccessFile ZipFile JarFile
	forEachLine useLines bufferedReader reader invariantSeparatorsPath absolutePath canonicalPath path
	canonicalFile absoluteFile storeFile includeBuild zipTree tarTree flatDir dirs manifest FileSystems getPath toFile toPath`)

// plainNames are the Kotlin, Java and Gradle names that read no path.
var plainNames = wordSet(`
	Boolean Byte ByteArray ByteArrayInputStream ByteArrayOutputStream BufferedImage Double Exec Float
	GradleException IllegalStateException Int List Long Map Pair Regex Set String StringBuilder Triple
	ZipEntry ZipInputStream ZipOutputStream IllegalArgumentException
	FAIL_ON_PROJECT_REPOS PREFER_PROJECT PREFER_SETTINGS TYPE_INT_ARGB UTF_8 VERSION_11 VERSION_17 VERSION_21
	JVM_11 JVM_17 JVM_21

	add addAll all also and any append appendLine apply asSequence associate associateBy associateWith
	average buildList buildMap buildSet buildString byteArrayOf check checkNotNull chunked coerceAtLeast
	coerceAtMost coerceIn compareTo component1 component2 contains containsAll containsKey containsValue
	contentEquals count digest distinct distinctBy downTo drop dropLast emptyList emptyMap emptySet endsWith
	entries equals error filter filterIsInstance filterKeys filterNot filterNotNull filterValues find first
	firstOrNull flatMap flatten fold forEach forEachIndexed format getOrDefault getOrElse getOrNull
	getOrPut getValue groupBy groupValues hashCode ifBlank ifEmpty indexOf indices info inv isBlank isEmpty
	isFailure isNaN isNotBlank isNotEmpty isNullOrBlank isNullOrEmpty isSuccess items iterator java
	joinToString key keys last lastIndex lastOrNull lazy length let lineSequence lines linkedMapOf listOf
	listOfNotNull logger lowercase map mapIndexed mapNotNull mapOf mapTo mapValues matches max maxOf
	maxOrNull message min minOf minOrNull minus mod mutableListOf mutableMapOf mutableSetOf none
	ofEpochSecond onEach or orEmpty padEnd padStart partition plus plusAssign print println put putAll
	quiet debug warn lifecycle reduce remove removeAll removePrefix removeSuffix repeat replace require
	requireNotNull reversed run runCatching second separatorChar setOf setOfNotNull shl shr shuffled single
	singleOrNull size sort sorted sortedBy sortedByDescending sortedDescending split startsWith step
	substring substringAfter substringAfterLast substringBefore substringBeforeLast sum sumOf take
	takeIf takeLast takeUnless third to toBoolean toByteArray toDouble toFloat toInt toIntOrNull toList
	toLong toLongOrNull toMap toMutableList toMutableMap toMutableSet toRegex toSet toString trim
	trimEnd trimIndent trimMargin trimStart until uppercase use values xor zip toChar toUpperCase
	toLowerCase ignoreCase

	childNodes closeEntry getElementsByTagName getInstance getNamedItem getRGB setRGB height width item
	newDocumentBuilder newInstance nextEntry nodeName nodeValue putNextEntry read write writeBytes
	writeText delete deleteRecursively mkdirs mkdir getenv getProperty getProperties setProperty
	createNewFile

	abiFilters activate afterEvaluate alias allTasks allWarningsAsErrors android androidResources
	androidTestImplementation androidTestUtil annotationProcessor api apiLevel applicationId
	applicationIdSuffix args artifactId artifacts assembleTask assets attributes avdName baselineProfile
	beforeEvaluate buildConfig buildConfigField buildDir buildDirectory buildFeatures buildTypes buildscript classes
	classpath cmake coerceInputValues commandLine compileOnly compileOptions compileSdk compilerOptions
	components compose composeCompiler configurations configure configureEach consumerProguardFiles
	content convention create credentials currentProject debugImplementation debugSymbolLevel
	defaultConfig dependencies dependencyResolutionManagement dependencySubstitution dependsOn description
	device dexLayoutOptimization dimension disabledForTestTasks distribution doFirst doLast
	doNotTrackState enabled enforcedPlatform environment environmentVariable exclude excludes
	exclusiveContent exec exitValue experimentalProperties ext extension extensions
	externalNativeBuild extra filters finalizedBy findByName findProperty flavorDimensions force
	forRepository freeCompilerArgs generateLocaleConfig getByName getByType getDefaultProguardFile
	getDependencies glesRenderer google gradle gradlePluginPortal gradleProperty gradleVersion group groupId
	hardwareProfile has hasProperty id implementation include includeEmptyDirs includeGroup includeGroupAndSubgroups includeGroupByRegex
	includeModule initWith inputs instrumentation isCanBeConsumed isCanBeResolved isCoreLibraryDesugaringEnabled
	isDebuggable isEnabled isIgnoreExitValue isIncludeAndroidResources isMinifyEnabled isPresent
	isPseudoLocalesEnabled isReturnDefaultValues isShrinkResources isTransitive jniLibs junit jvmTarget
	jvmToolchain keyAlias keyPassword kotlin kotlinOptions kover ksp languageVersion
	libraries library licenses license lint lists localDevices localeFilters managedDevices
	mapProperty matching matchingFallbacks maven mavenCentral mavenLocal maxHeapSize minBound
	minSdk minorApiLevel model module mustRunAfter name named namespace ndk onlyIf options orElse orNull
	outputs overwrite packaging password platform pluginManagement pluginManager plugins pom
	primaryAbi proguardFiles project projects properties property provider providers publications
	publishing register registering release releaseCommitDate releaseCommitSha render reports repositories
	repositoriesMode resources result rootProject rule runtimeOnly sharedLibs shouldRunAfter signingConfig
	signingConfigs singleVariant sourceCompatibility sourceSets spotless stabilityConfigurationFiles
	standardOutput startParameter storePassword subprojects allprojects substitute systemImageSource
	systemProperty systemProperties target targetCompatibility targetExclude targetProjectPath targetSdk
	taskGraph taskNames tasks temporaryDir testFixtures testFixturesApi testImplementation
	testInstrumentationRunner testInstrumentationRunnerArguments testOptions testRuntimeOnly test
	unitTests url useConnectedDevices useJUnit useJUnitPlatform username using variant variantFilter
	verify version versionCatalogs versionCode versionName versionNameSuffix versions whenReady withId withPlugin
	withType workingDir xml xmlFile html debug main getting creating existing settings parent plugin
	getDefault MavenPublication Charsets java-library java-gradle-plugin java-test-fixtures kotlin-dsl
	maven-publish version-catalog gradlePropertiesPrefixedBy ktlint kotlinGradle standardError`)

func wordSet(text string) map[string]bool {
	set := map[string]bool{}
	for _, word := range strings.Fields(text) {
		set[word] = true
	}
	return set
}

var (
	plainName = regexp.MustCompile(`^[A-Za-z_]\w*$`)
	nameToken = regexp.MustCompile("`[^`\n]*`|[0-9][\\w.]*|[A-Za-z_]\\w*")
	// skippedName is text whose names are no use of a value: an import, a
	// package, an annotation or a label, and a version catalog or project
	// accessor, which other checks read.
	skippedName = regexp.MustCompile(`(?m)^\s*(?:import|package)\s[^\n;]*|@(?:\w+:)?[A-Za-z_]\w*|\b[A-Za-z_]\w*@|\b(?:libs|projects)(?:\s*\.\s*[A-Za-z_]\w*)+`)
	// packagePrefix is the package of a qualified type: java.util. in
	// java.util.Properties().
	packagePrefix = regexp.MustCompile(`\b(?:java|javax|org|com|kotlin|groovy|androidx)(?:\s*\.\s*[a-z]\w*)+\s*\.\s*([A-Z])`)
	// declaredName finds the names a build file gives its own values,
	// functions, types and parameters.
	declaredName      = regexp.MustCompile(`\b(?:val|var|fun|class|object|interface)\s+(?:<[^>\n]*>\s*)?([A-Za-z_]\w*)\b(?:\s*[^.\w\s<?]|\s*$|\s+[^.\s])`)
	declaredExtension = regexp.MustCompile(`\b(?:val|var|fun)\s+(?:<[^>\n]*>\s*)?[A-Za-z_][\w.<>?]*\.([A-Za-z_]\w*)`)
	declaredParameter = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*:(?:[^:]|$)`)
	declaredGroup     = regexp.MustCompile(`\{\s*([\w\s,():<>?.]*?)->|\bva[lr]\s*\(([^)]*)\)|\bfor\s*\(\s*\(?([\w\s,:]*?)\)?\s+in\b`)
	declaredType      = regexp.MustCompile(`\b(?:class|object|interface)\b`)
	// receiverType is a function type or extension that gives a block a
	// receiver this reader does not follow: Directory.() -> T, fun Directory.f().
	receiverType = regexp.MustCompile(`\w[>?]?\s*\.\s*\(|\bfun\s+(?:<[^>\n]*>\s*)?(?:[\w.]*\.)?(?:Directory|DirectoryProperty|Project|ProjectLayout|Settings|Gradle)\??\s*\.`)
	// scopeCall opens a block whose bare calls run on the receiver before it:
	// dir.apply {, dir.run {.
	scopeCall = regexp.MustCompile(`\.\s*(?:apply|run)\s*\{`)
	// barePath is a path call with no receiver written before it.
	barePath = regexp.MustCompile(`(?:^|[^.\w\s:])\s*(?:file|files|fileTree|dir|uri|project)\s*\(|(?m:^)\s*(?:file|files|fileTree|dir|uri|project)\s*\(`)
	// pathOperator is the Kotlin DSL's File / String.
	pathOperator = regexp.MustCompile(`/\s*["(]`)
	// urlLiteral is a string that names a local file as a URL.
	urlLiteral = regexp.MustCompile(`(?i)["'](?:jar:)?file:`)
	// absoluteLiteral is a path from the filesystem root, which can point
	// back into the checkout whatever call takes it.
	absoluteLiteral = regexp.MustCompile(`["'](?:/[\w.$]|[A-Za-z]:[\\/])[^"'\n]*|\+\s*["']/["']|["']/["']\s*\+`)
	// embeddedPath is an absolute path, or one that leaves the project,
	// inside a longer text: "cat ../core/x", "--dir=/work/core", "-I../core".
	embeddedPath = regexp.MustCompile(`["'][^"'\n]*(?:[\s=:,;]/[\w.$]|[^"'/.\n]\.\./|[\s=:,;](?:[^\s"']*/)?\.\.["'\s])[^"'\n]*|["'][-@]\w*/[\w.$][^"'\n]*`)
	// thisReceiver names the receiver of the block around it, as a bare call
	// does.
	thisReceiver = regexp.MustCompile(`\bthis(?:@\w+)?\s*\.\s*`)
)

// receiverNames are path names a File or Directory answers. With no receiver
// written, the block around the call gives one: with(dir) { resolve("x") }.
var receiverNames = wordSet(`
	asFile asFileTree copyRecursively copyTo exists inputStream isDirectory isFile listFiles parentFile
	readBytes readLines readText relativeTo resolve resolveSibling walk walkBottomUp walkTopDown
	forEachLine useLines bufferedReader reader absoluteFile canonicalFile absolutePath canonicalPath`)

// blankStrings returns text with the contents of every string blanked.
func blankStrings(text string) string {
	out := []byte(text)
	for i := 0; i < len(text); {
		if text[i] != '"' && text[i] != '\'' {
			i++
			continue
		}
		end, _ := skipString(text, i)
		for at := i + 1; at < end-1; at++ {
			if out[at] != '\n' {
				out[at] = ' '
			}
		}
		i = end
	}
	return string(out)
}

// codeParts returns the code of build with its strings blanked, and the code
// of every template in those strings, at any depth.
func codeParts(build string) []string {
	parts := []string{blankStrings(build)}
	for _, expression := range templateCode(build) {
		parts = append(parts, codeParts(expression)...)
	}
	return parts
}

// unknown is a use this reader does not know, and the knownNames entry that
// vouches for it. A path, an operator, a call that gives a block another
// receiver and a member that takes a path elsewhere have none: a name stands
// for every use of it.
type unknown struct{ text, entry string }

// unknownNames returns the uses in a build or settings file that this reader
// does not know, each once.
func unknownNames(build string, vouched []string) []unknown {
	var found []unknown
	add := func(text, entry string) {
		if !slices.ContainsFunc(found, func(u unknown) bool { return u.text == text }) {
			found = append(found, unknown{text, entry})
		}
	}
	for _, pattern := range []*regexp.Regexp{urlLiteral, absoluteLiteral, embeddedPath} {
		for _, literal := range pattern.FindAllString(build, -1) {
			add(literal, "")
		}
	}
	parts := codeParts(build)
	for i, code := range parts {
		parts[i] = thisReceiver.ReplaceAllString(code, "")
	}
	declared, members := map[string]bool{}, map[string]bool{}
	for _, code := range parts {
		for _, m := range declaredExtension.FindAllStringSubmatch(code, -1) {
			declared[m[1]], members[m[1]] = true, true
		}
		for _, pattern := range []*regexp.Regexp{declaredName, declaredParameter} {
			for _, m := range pattern.FindAllStringSubmatch(code, -1) {
				declared[m[1]] = true
			}
		}
		for _, m := range declaredGroup.FindAllStringSubmatch(code, -1) {
			for _, name := range nameToken.FindAllString(strings.Join(m[1:], " "), -1) {
				declared[name] = true
			}
		}
	}
	// A value of a type the file declares has the members it declares.
	if declaredType.MatchString(parts[0]) {
		members = declared
	}
	for _, code := range parts {
		for _, m := range receiverType.FindAllString(code, -1) {
			add(strings.TrimSpace(m), "")
		}
		if pathOperator.MatchString(code) {
			add("/", "")
		}
		for _, m := range scopeCall.FindAllStringIndex(code, -1) {
			end := closerOf(code[m[1]:])
			if end < 0 {
				add(strings.TrimSpace(code[m[0]:m[1]]), "")
				continue
			}
			if !strings.HasSuffix(strings.TrimSpace(code[:m[0]]), "Properties()") && barePath.MatchString(code[m[1]:m[1]+end]) {
				add(strings.TrimSpace(code[m[0]:m[1]]), "")
			}
		}
		blank := func(match string) string { return strings.Repeat(" ", len(match)) }
		code = skippedName.ReplaceAllStringFunc(code, blank)
		code = packagePrefix.ReplaceAllStringFunc(code, func(match string) string {
			return strings.Repeat(" ", len(match)-1) + match[len(match)-1:]
		})
		for _, at := range nameToken.FindAllStringIndex(code, -1) {
			name := strings.Trim(code[at[0]:at[1]], "`")
			if name[0] >= '0' && name[0] <= '9' || kotlinWords[name] || slices.Contains(vouched, name) {
				continue
			}
			before, after := strings.TrimRight(code[:at[0]], " \t\r\n"), strings.TrimLeft(code[at[1]:], " \t\r\n")
			member := strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "..")
			if !member && declared[name] || member && members[name] {
				continue
			}
			if !member && receiverNames[name] && (name != "parentFile" || !strings.HasPrefix(after, ".mkdirs()")) {
				add(name, "")
				continue
			}
			// projectDir.parentFile leaves the module, and a walk or a listing
			// from there names no path to record.
			if member && (name == "parent" || name == "parentFile" && !strings.HasPrefix(after, ".mkdirs()")) {
				add(name, "")
				continue
			}
			if plainNames[name] || pathNames[name] {
				continue
			}
			// A type that is named and not called constructs nothing.
			if !member && name[0] >= 'A' && name[0] <= 'Z' && !strings.HasPrefix(after, "(") && !strings.HasPrefix(after, "{") {
				continue
			}
			entry := name
			if !plainName.MatchString(name) {
				entry = ""
			}
			add(name, entry)
		}
	}
	return found
}
