package erref

// NTStatus values are published at https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-erref/596a1078-e883-4972-9bbc-49e60bebca55
type NtStatus uint32

func (e NtStatus) Error() string {
	return text(e)
}

const (
	STATUS_SUCCESS                                                     NtStatus = 0x00000000
	STATUS_WAIT_0                                                      NtStatus = 0x00000000
	STATUS_WAIT_1                                                      NtStatus = 0x00000001
	STATUS_WAIT_2                                                      NtStatus = 0x00000002
	STATUS_WAIT_3                                                      NtStatus = 0x00000003
	STATUS_WAIT_63                                                     NtStatus = 0x0000003F
	STATUS_ABANDONED                                                   NtStatus = 0x00000080
	STATUS_ABANDONED_WAIT_0                                            NtStatus = 0x00000080
	STATUS_ABANDONED_WAIT_63                                           NtStatus = 0x000000BF
	STATUS_USER_APC                                                    NtStatus = 0x000000C0
	STATUS_ALERTED                                                     NtStatus = 0x00000101
	STATUS_TIMEOUT                                                     NtStatus = 0x00000102
	STATUS_PENDING                                                     NtStatus = 0x00000103
	STATUS_REPARSE                                                     NtStatus = 0x00000104
	STATUS_MORE_ENTRIES                                                NtStatus = 0x00000105
	STATUS_NOT_ALL_ASSIGNED                                            NtStatus = 0x00000106
	STATUS_SOME_NOT_MAPPED                                             NtStatus = 0x00000107
	STATUS_OPLOCK_BREAK_IN_PROGRESS                                    NtStatus = 0x00000108
	STATUS_VOLUME_MOUNTED                                              NtStatus = 0x00000109
	STATUS_RXACT_COMMITTED                                             NtStatus = 0x0000010A
	STATUS_NOTIFY_CLEANUP                                              NtStatus = 0x0000010B
	STATUS_NOTIFY_ENUM_DIR                                             NtStatus = 0x0000010C
	STATUS_NO_QUOTAS_FOR_ACCOUNT                                       NtStatus = 0x0000010D
	STATUS_PRIMARY_TRANSPORT_CONNECT_FAILED                            NtStatus = 0x0000010E
	STATUS_PAGE_FAULT_TRANSITION                                       NtStatus = 0x00000110
	STATUS_PAGE_FAULT_DEMAND_ZERO                                      NtStatus = 0x00000111
	STATUS_PAGE_FAULT_COPY_ON_WRITE                                    NtStatus = 0x00000112
	STATUS_PAGE_FAULT_GUARD_PAGE                                       NtStatus = 0x00000113
	STATUS_PAGE_FAULT_PAGING_FILE                                      NtStatus = 0x00000114
	STATUS_CACHE_PAGE_LOCKED                                           NtStatus = 0x00000115
	STATUS_CRASH_DUMP                                                  NtStatus = 0x00000116
	STATUS_BUFFER_ALL_ZEROS                                            NtStatus = 0x00000117
	STATUS_REPARSE_OBJECT                                              NtStatus = 0x00000118
	STATUS_RESOURCE_REQUIREMENTS_CHANGED                               NtStatus = 0x00000119
	STATUS_TRANSLATION_COMPLETE                                        NtStatus = 0x00000120
	STATUS_DS_MEMBERSHIP_EVALUATED_LOCALLY                             NtStatus = 0x00000121
	STATUS_NOTHING_TO_TERMINATE                                        NtStatus = 0x00000122
	STATUS_PROCESS_NOT_IN_JOB                                          NtStatus = 0x00000123
	STATUS_PROCESS_IN_JOB                                              NtStatus = 0x00000124
	STATUS_VOLSNAP_HIBERNATE_READY                                     NtStatus = 0x00000125
	STATUS_FSFILTER_OP_COMPLETED_SUCCESSFULLY                          NtStatus = 0x00000126
	STATUS_INTERRUPT_VECTOR_ALREADY_CONNECTED                          NtStatus = 0x00000127
	STATUS_INTERRUPT_STILL_CONNECTED                                   NtStatus = 0x00000128
	STATUS_PROCESS_CLONED                                              NtStatus = 0x00000129
	STATUS_FILE_LOCKED_WITH_ONLY_READERS                               NtStatus = 0x0000012A
	STATUS_FILE_LOCKED_WITH_WRITERS                                    NtStatus = 0x0000012B
	STATUS_RESOURCEMANAGER_READ_ONLY                                   NtStatus = 0x00000202
	STATUS_WAIT_FOR_OPLOCK                                             NtStatus = 0x00000367
	DBG_EXCEPTION_HANDLED                                              NtStatus = 0x00010001
	DBG_CONTINUE                                                       NtStatus = 0x00010002
	STATUS_FLT_IO_COMPLETE                                             NtStatus = 0x001C0001
	STATUS_FILE_NOT_AVAILABLE                                          NtStatus = 0xC0000467
	STATUS_CALLBACK_RETURNED_THREAD_AFFINITY                           NtStatus = 0xC0000721
	STATUS_OBJECT_NAME_EXISTS                                          NtStatus = 0x40000000
	STATUS_THREAD_WAS_SUSPENDED                                        NtStatus = 0x40000001
	STATUS_WORKING_SET_LIMIT_RANGE                                     NtStatus = 0x40000002
	STATUS_IMAGE_NOT_AT_BASE                                           NtStatus = 0x40000003
	STATUS_RXACT_STATE_CREATED                                         NtStatus = 0x40000004
	STATUS_SEGMENT_NOTIFICATION                                        NtStatus = 0x40000005
	STATUS_LOCAL_USER_SESSION_KEY                                      NtStatus = 0x40000006
	STATUS_BAD_CURRENT_DIRECTORY                                       NtStatus = 0x40000007
	STATUS_SERIAL_MORE_WRITES                                          NtStatus = 0x40000008
	STATUS_REGISTRY_RECOVERED                                          NtStatus = 0x40000009
	STATUS_FT_READ_RECOVERY_FROM_BACKUP                                NtStatus = 0x4000000A
	STATUS_FT_WRITE_RECOVERY                                           NtStatus = 0x4000000B
	STATUS_SERIAL_COUNTER_TIMEOUT                                      NtStatus = 0x4000000C
	STATUS_NULL_LM_PASSWORD                                            NtStatus = 0x4000000D
	STATUS_IMAGE_MACHINE_TYPE_MISMATCH                                 NtStatus = 0x4000000E
	STATUS_RECEIVE_PARTIAL                                             NtStatus = 0x4000000F
	STATUS_RECEIVE_EXPEDITED                                           NtStatus = 0x40000010
	STATUS_RECEIVE_PARTIAL_EXPEDITED                                   NtStatus = 0x40000011
	STATUS_EVENT_DONE                                                  NtStatus = 0x40000012
	STATUS_EVENT_PENDING                                               NtStatus = 0x40000013
	STATUS_CHECKING_FILE_SYSTEM                                        NtStatus = 0x40000014
	STATUS_FATAL_APP_EXIT                                              NtStatus = 0x40000015
	STATUS_PREDEFINED_HANDLE                                           NtStatus = 0x40000016
	STATUS_WAS_UNLOCKED                                                NtStatus = 0x40000017
	STATUS_SERVICE_NOTIFICATION                                        NtStatus = 0x40000018
	STATUS_WAS_LOCKED                                                  NtStatus = 0x40000019
	STATUS_LOG_HARD_ERROR                                              NtStatus = 0x4000001A
	STATUS_ALREADY_WIN32                                               NtStatus = 0x4000001B
	STATUS_WX86_UNSIMULATE                                             NtStatus = 0x4000001C
	STATUS_WX86_CONTINUE                                               NtStatus = 0x4000001D
	STATUS_WX86_SINGLE_STEP                                            NtStatus = 0x4000001E
	STATUS_WX86_BREAKPOINT                                             NtStatus = 0x4000001F
	STATUS_WX86_EXCEPTION_CONTINUE                                     NtStatus = 0x40000020
	STATUS_WX86_EXCEPTION_LASTCHANCE                                   NtStatus = 0x40000021
	STATUS_WX86_EXCEPTION_CHAIN                                        NtStatus = 0x40000022
	STATUS_IMAGE_MACHINE_TYPE_MISMATCH_EXE                             NtStatus = 0x40000023
	STATUS_NO_YIELD_PERFORMED                                          NtStatus = 0x40000024
	STATUS_TIMER_RESUME_IGNORED                                        NtStatus = 0x40000025
	STATUS_ARBITRATION_UNHANDLED                                       NtStatus = 0x40000026
	STATUS_CARDBUS_NOT_SUPPORTED                                       NtStatus = 0x40000027
	STATUS_WX86_CREATEWX86TIB                                          NtStatus = 0x40000028
	STATUS_MP_PROCESSOR_MISMATCH                                       NtStatus = 0x40000029
	STATUS_HIBERNATED                                                  NtStatus = 0x4000002A
	STATUS_RESUME_HIBERNATION                                          NtStatus = 0x4000002B
	STATUS_FIRMWARE_UPDATED                                            NtStatus = 0x4000002C
	STATUS_DRIVERS_LEAKING_LOCKED_PAGES                                NtStatus = 0x4000002D
	STATUS_MESSAGE_RETRIEVED                                           NtStatus = 0x4000002E
	STATUS_SYSTEM_POWERSTATE_TRANSITION                                NtStatus = 0x4000002F
	STATUS_ALPC_CHECK_COMPLETION_LIST                                  NtStatus = 0x40000030
	STATUS_SYSTEM_POWERSTATE_COMPLEX_TRANSITION                        NtStatus = 0x40000031
	STATUS_ACCESS_AUDIT_BY_POLICY                                      NtStatus = 0x40000032
	STATUS_ABANDON_HIBERFILE                                           NtStatus = 0x40000033
	STATUS_BIZRULES_NOT_ENABLED                                        NtStatus = 0x40000034
	STATUS_WAKE_SYSTEM                                                 NtStatus = 0x40000294
	STATUS_DS_SHUTTING_DOWN                                            NtStatus = 0x40000370
	DBG_REPLY_LATER                                                    NtStatus = 0x40010001
	DBG_UNABLE_TO_PROVIDE_HANDLE                                       NtStatus = 0x40010002
	DBG_TERMINATE_THREAD                                               NtStatus = 0x40010003
	DBG_TERMINATE_PROCESS                                              NtStatus = 0x40010004
	DBG_CONTROL_C                                                      NtStatus = 0x40010005
	DBG_PRINTEXCEPTION_C                                               NtStatus = 0x40010006
	DBG_RIPEXCEPTION                                                   NtStatus = 0x40010007
	DBG_CONTROL_BREAK                                                  NtStatus = 0x40010008
	DBG_COMMAND_EXCEPTION                                              NtStatus = 0x40010009
	RPC_NT_UUID_LOCAL_ONLY                                             NtStatus = 0x40020056
	RPC_NT_SEND_INCOMPLETE                                             NtStatus = 0x400200AF
	STATUS_CTX_CDM_CONNECT                                             NtStatus = 0x400A0004
	STATUS_CTX_CDM_DISCONNECT                                          NtStatus = 0x400A0005
	STATUS_SXS_RELEASE_ACTIVATION_CONTEXT                              NtStatus = 0x4015000D
	STATUS_RECOVERY_NOT_NEEDED                                         NtStatus = 0x40190034
	STATUS_RM_ALREADY_STARTED                                          NtStatus = 0x40190035
	STATUS_LOG_NO_RESTART                                              NtStatus = 0x401A000C
	STATUS_VIDEO_DRIVER_DEBUG_REPORT_REQUEST                           NtStatus = 0x401B00EC
	STATUS_GRAPHICS_PARTIAL_DATA_POPULATED                             NtStatus = 0x401E000A
	STATUS_GRAPHICS_DRIVER_MISMATCH                                    NtStatus = 0x401E0117
	STATUS_GRAPHICS_MODE_NOT_PINNED                                    NtStatus = 0x401E0307
	STATUS_GRAPHICS_NO_PREFERRED_MODE                                  NtStatus = 0x401E031E
	STATUS_GRAPHICS_DATASET_IS_EMPTY                                   NtStatus = 0x401E034B
	STATUS_GRAPHICS_NO_MORE_ELEMENTS_IN_DATASET                        NtStatus = 0x401E034C
	STATUS_GRAPHICS_PATH_CONTENT_GEOMETRY_TRANSFORMATION_NOT_PINNED    NtStatus = 0x401E0351
	STATUS_GRAPHICS_UNKNOWN_CHILD_STATUS                               NtStatus = 0x401E042F
	STATUS_GRAPHICS_LEADLINK_START_DEFERRED                            NtStatus = 0x401E0437
	STATUS_GRAPHICS_POLLING_TOO_FREQUENTLY                             NtStatus = 0x401E0439
	STATUS_GRAPHICS_START_DEFERRED                                     NtStatus = 0x401E043A
	STATUS_NDIS_INDICATION_REQUIRED                                    NtStatus = 0x40230001
	STATUS_GUARD_PAGE_VIOLATION                                        NtStatus = 0x80000001
	STATUS_DATATYPE_MISALIGNMENT                                       NtStatus = 0x80000002
	STATUS_BREAKPOINT                                                  NtStatus = 0x80000003
	STATUS_SINGLE_STEP                                                 NtStatus = 0x80000004
	STATUS_BUFFER_OVERFLOW                                             NtStatus = 0x80000005
	STATUS_NO_MORE_FILES                                               NtStatus = 0x80000006
	STATUS_WAKE_SYSTEM_DEBUGGER                                        NtStatus = 0x80000007
	STATUS_HANDLES_CLOSED                                              NtStatus = 0x8000000A
	STATUS_NO_INHERITANCE                                              NtStatus = 0x8000000B
	STATUS_GUID_SUBSTITUTION_MADE                                      NtStatus = 0x8000000C
	STATUS_PARTIAL_COPY                                                NtStatus = 0x8000000D
	STATUS_DEVICE_PAPER_EMPTY                                          NtStatus = 0x8000000E
	STATUS_DEVICE_POWERED_OFF                                          NtStatus = 0x8000000F
	STATUS_DEVICE_OFF_LINE                                             NtStatus = 0x80000010
	STATUS_DEVICE_BUSY                                                 NtStatus = 0x80000011
	STATUS_NO_MORE_EAS                                                 NtStatus = 0x80000012
	STATUS_INVALID_EA_NAME                                             NtStatus = 0x80000013
	STATUS_EA_LIST_INCONSISTENT                                        NtStatus = 0x80000014
	STATUS_INVALID_EA_FLAG                                             NtStatus = 0x80000015
	STATUS_VERIFY_REQUIRED                                             NtStatus = 0x80000016
	STATUS_EXTRANEOUS_INFORMATION                                      NtStatus = 0x80000017
	STATUS_RXACT_COMMIT_NECESSARY                                      NtStatus = 0x80000018
	STATUS_NO_MORE_ENTRIES                                             NtStatus = 0x8000001A
	STATUS_FILEMARK_DETECTED                                           NtStatus = 0x8000001B
	STATUS_MEDIA_CHANGED                                               NtStatus = 0x8000001C
	STATUS_BUS_RESET                                                   NtStatus = 0x8000001D
	STATUS_END_OF_MEDIA                                                NtStatus = 0x8000001E
	STATUS_BEGINNING_OF_MEDIA                                          NtStatus = 0x8000001F
	STATUS_MEDIA_CHECK                                                 NtStatus = 0x80000020
	STATUS_SETMARK_DETECTED                                            NtStatus = 0x80000021
	STATUS_NO_DATA_DETECTED                                            NtStatus = 0x80000022
	STATUS_REDIRECTOR_HAS_OPEN_HANDLES                                 NtStatus = 0x80000023
	STATUS_SERVER_HAS_OPEN_HANDLES                                     NtStatus = 0x80000024
	STATUS_ALREADY_DISCONNECTED                                        NtStatus = 0x80000025
	STATUS_LONGJUMP                                                    NtStatus = 0x80000026
	STATUS_CLEANER_CARTRIDGE_INSTALLED                                 NtStatus = 0x80000027
	STATUS_PLUGPLAY_QUERY_VETOED                                       NtStatus = 0x80000028
	STATUS_UNWIND_CONSOLIDATE                                          NtStatus = 0x80000029
	STATUS_REGISTRY_HIVE_RECOVERED                                     NtStatus = 0x8000002A
	STATUS_DLL_MIGHT_BE_INSECURE                                       NtStatus = 0x8000002B
	STATUS_DLL_MIGHT_BE_INCOMPATIBLE                                   NtStatus = 0x8000002C
	STATUS_STOPPED_ON_SYMLINK                                          NtStatus = 0x8000002D
	STATUS_DEVICE_REQUIRES_CLEANING                                    NtStatus = 0x80000288
	STATUS_DEVICE_DOOR_OPEN                                            NtStatus = 0x80000289
	STATUS_DATA_LOST_REPAIR                                            NtStatus = 0x80000803
	DBG_EXCEPTION_NOT_HANDLED                                          NtStatus = 0x80010001
	STATUS_CLUSTER_NODE_ALREADY_UP                                     NtStatus = 0x80130001
	STATUS_CLUSTER_NODE_ALREADY_DOWN                                   NtStatus = 0x80130002
	STATUS_CLUSTER_NETWORK_ALREADY_ONLINE                              NtStatus = 0x80130003
	STATUS_CLUSTER_NETWORK_ALREADY_OFFLINE                             NtStatus = 0x80130004
	STATUS_CLUSTER_NODE_ALREADY_MEMBER                                 NtStatus = 0x80130005
	STATUS_COULD_NOT_RESIZE_LOG                                        NtStatus = 0x80190009
	STATUS_NO_TXF_METADATA                                             NtStatus = 0x80190029
	STATUS_CANT_RECOVER_WITH_HANDLE_OPEN                               NtStatus = 0x80190031
	STATUS_TXF_METADATA_ALREADY_PRESENT                                NtStatus = 0x80190041
	STATUS_TRANSACTION_SCOPE_CALLBACKS_NOT_SET                         NtStatus = 0x80190042
	STATUS_VIDEO_HUNG_DISPLAY_DRIVER_THREAD_RECOVERED                  NtStatus = 0x801B00EB
	STATUS_FLT_BUFFER_TOO_SMALL                                        NtStatus = 0x801C0001
	STATUS_FVE_PARTIAL_METADATA                                        NtStatus = 0x80210001
	STATUS_FVE_TRANSIENT_STATE                                         NtStatus = 0x80210002
	STATUS_UNSUCCESSFUL                                                NtStatus = 0xC0000001
	STATUS_NOT_IMPLEMENTED                                             NtStatus = 0xC0000002
	STATUS_INVALID_INFO_CLASS                                          NtStatus = 0xC0000003
	STATUS_INFO_LENGTH_MISMATCH                                        NtStatus = 0xC0000004
	STATUS_ACCESS_VIOLATION                                            NtStatus = 0xC0000005
	STATUS_IN_PAGE_ERROR                                               NtStatus = 0xC0000006
	STATUS_PAGEFILE_QUOTA                                              NtStatus = 0xC0000007
	STATUS_INVALID_HANDLE                                              NtStatus = 0xC0000008
	STATUS_BAD_INITIAL_STACK                                           NtStatus = 0xC0000009
	STATUS_BAD_INITIAL_PC                                              NtStatus = 0xC000000A
	STATUS_INVALID_CID                                                 NtStatus = 0xC000000B
	STATUS_TIMER_NOT_CANCELED                                          NtStatus = 0xC000000C
	STATUS_INVALID_PARAMETER                                           NtStatus = 0xC000000D
	STATUS_NO_SUCH_DEVICE                                              NtStatus = 0xC000000E
	STATUS_NO_SUCH_FILE                                                NtStatus = 0xC000000F
	STATUS_INVALID_DEVICE_REQUEST                                      NtStatus = 0xC0000010
	STATUS_END_OF_FILE                                                 NtStatus = 0xC0000011
	STATUS_WRONG_VOLUME                                                NtStatus = 0xC0000012
	STATUS_NO_MEDIA_IN_DEVICE                                          NtStatus = 0xC0000013
	STATUS_UNRECOGNIZED_MEDIA                                          NtStatus = 0xC0000014
	STATUS_NONEXISTENT_SECTOR                                          NtStatus = 0xC0000015
	STATUS_MORE_PROCESSING_REQUIRED                                    NtStatus = 0xC0000016
	STATUS_NO_MEMORY                                                   NtStatus = 0xC0000017
	STATUS_CONFLICTING_ADDRESSES                                       NtStatus = 0xC0000018
	STATUS_NOT_MAPPED_VIEW                                             NtStatus = 0xC0000019
	STATUS_UNABLE_TO_FREE_VM                                           NtStatus = 0xC000001A
	STATUS_UNABLE_TO_DELETE_SECTION                                    NtStatus = 0xC000001B
	STATUS_INVALID_SYSTEM_SERVICE                                      NtStatus = 0xC000001C
	STATUS_ILLEGAL_INSTRUCTION                                         NtStatus = 0xC000001D
	STATUS_INVALID_LOCK_SEQUENCE                                       NtStatus = 0xC000001E
	STATUS_INVALID_VIEW_SIZE                                           NtStatus = 0xC000001F
	STATUS_INVALID_FILE_FOR_SECTION                                    NtStatus = 0xC0000020
	STATUS_ALREADY_COMMITTED                                           NtStatus = 0xC0000021
	STATUS_ACCESS_DENIED                                               NtStatus = 0xC0000022
	STATUS_BUFFER_TOO_SMALL                                            NtStatus = 0xC0000023
	STATUS_OBJECT_TYPE_MISMATCH                                        NtStatus = 0xC0000024
	STATUS_NONCONTINUABLE_EXCEPTION                                    NtStatus = 0xC0000025
	STATUS_INVALID_DISPOSITION                                         NtStatus = 0xC0000026
	STATUS_UNWIND                                                      NtStatus = 0xC0000027
	STATUS_BAD_STACK                                                   NtStatus = 0xC0000028
	STATUS_INVALID_UNWIND_TARGET                                       NtStatus = 0xC0000029
	STATUS_NOT_LOCKED                                                  NtStatus = 0xC000002A
	STATUS_PARITY_ERROR                                                NtStatus = 0xC000002B
	STATUS_UNABLE_TO_DECOMMIT_VM                                       NtStatus = 0xC000002C
	STATUS_NOT_COMMITTED                                               NtStatus = 0xC000002D
	STATUS_INVALID_PORT_ATTRIBUTES                                     NtStatus = 0xC000002E
	STATUS_PORT_MESSAGE_TOO_LONG                                       NtStatus = 0xC000002F
	STATUS_INVALID_PARAMETER_MIX                                       NtStatus = 0xC0000030
	STATUS_INVALID_QUOTA_LOWER                                         NtStatus = 0xC0000031
	STATUS_DISK_CORRUPT_ERROR                                          NtStatus = 0xC0000032
	STATUS_OBJECT_NAME_INVALID                                         NtStatus = 0xC0000033
	STATUS_OBJECT_NAME_NOT_FOUND                                       NtStatus = 0xC0000034
	STATUS_OBJECT_NAME_COLLISION                                       NtStatus = 0xC0000035
	STATUS_PORT_DISCONNECTED                                           NtStatus = 0xC0000037
	STATUS_DEVICE_ALREADY_ATTACHED                                     NtStatus = 0xC0000038
	STATUS_OBJECT_PATH_INVALID                                         NtStatus = 0xC0000039
	STATUS_OBJECT_PATH_NOT_FOUND                                       NtStatus = 0xC000003A
	STATUS_OBJECT_PATH_SYNTAX_BAD                                      NtStatus = 0xC000003B
	STATUS_DATA_OVERRUN                                                NtStatus = 0xC000003C
	STATUS_DATA_LATE_ERROR                                             NtStatus = 0xC000003D
	STATUS_DATA_ERROR                                                  NtStatus = 0xC000003E
	STATUS_CRC_ERROR                                                   NtStatus = 0xC000003F
	STATUS_SECTION_TOO_BIG                                             NtStatus = 0xC0000040
	STATUS_PORT_CONNECTION_REFUSED                                     NtStatus = 0xC0000041
	STATUS_INVALID_PORT_HANDLE                                         NtStatus = 0xC0000042
	STATUS_SHARING_VIOLATION                                           NtStatus = 0xC0000043
	STATUS_QUOTA_EXCEEDED                                              NtStatus = 0xC0000044
	STATUS_INVALID_PAGE_PROTECTION                                     NtStatus = 0xC0000045
	STATUS_MUTANT_NOT_OWNED                                            NtStatus = 0xC0000046
	STATUS_SEMAPHORE_LIMIT_EXCEEDED                                    NtStatus = 0xC0000047
	STATUS_PORT_ALREADY_SET                                            NtStatus = 0xC0000048
	STATUS_SECTION_NOT_IMAGE                                           NtStatus = 0xC0000049
	STATUS_SUSPEND_COUNT_EXCEEDED                                      NtStatus = 0xC000004A
	STATUS_THREAD_IS_TERMINATING                                       NtStatus = 0xC000004B
	STATUS_BAD_WORKING_SET_LIMIT                                       NtStatus = 0xC000004C
	STATUS_INCOMPATIBLE_FILE_MAP                                       NtStatus = 0xC000004D
	STATUS_SECTION_PROTECTION                                          NtStatus = 0xC000004E
	STATUS_EAS_NOT_SUPPORTED                                           NtStatus = 0xC000004F
	STATUS_EA_TOO_LARGE                                                NtStatus = 0xC0000050
	STATUS_NONEXISTENT_EA_ENTRY                                        NtStatus = 0xC0000051
	STATUS_NO_EAS_ON_FILE                                              NtStatus = 0xC0000052
	STATUS_EA_CORRUPT_ERROR                                            NtStatus = 0xC0000053
	STATUS_FILE_LOCK_CONFLICT                                          NtStatus = 0xC0000054
	STATUS_LOCK_NOT_GRANTED                                            NtStatus = 0xC0000055
	STATUS_DELETE_PENDING                                              NtStatus = 0xC0000056
	STATUS_CTL_FILE_NOT_SUPPORTED                                      NtStatus = 0xC0000057
	STATUS_UNKNOWN_REVISION                                            NtStatus = 0xC0000058
	STATUS_REVISION_MISMATCH                                           NtStatus = 0xC0000059
	STATUS_INVALID_OWNER                                               NtStatus = 0xC000005A
	STATUS_INVALID_PRIMARY_GROUP                                       NtStatus = 0xC000005B
	STATUS_NO_IMPERSONATION_TOKEN                                      NtStatus = 0xC000005C
	STATUS_CANT_DISABLE_MANDATORY                                      NtStatus = 0xC000005D
	STATUS_NO_LOGON_SERVERS                                            NtStatus = 0xC000005E
	STATUS_NO_SUCH_LOGON_SESSION                                       NtStatus = 0xC000005F
	STATUS_NO_SUCH_PRIVILEGE                                           NtStatus = 0xC0000060
	STATUS_PRIVILEGE_NOT_HELD                                          NtStatus = 0xC0000061
	STATUS_INVALID_ACCOUNT_NAME                                        NtStatus = 0xC0000062
	STATUS_USER_EXISTS                                                 NtStatus = 0xC0000063
	STATUS_NO_SUCH_USER                                                NtStatus = 0xC0000064
	STATUS_GROUP_EXISTS                                                NtStatus = 0xC0000065
	STATUS_NO_SUCH_GROUP                                               NtStatus = 0xC0000066
	STATUS_MEMBER_IN_GROUP                                             NtStatus = 0xC0000067
	STATUS_MEMBER_NOT_IN_GROUP                                         NtStatus = 0xC0000068
	STATUS_LAST_ADMIN                                                  NtStatus = 0xC0000069
	STATUS_WRONG_PASSWORD                                              NtStatus = 0xC000006A
	STATUS_ILL_FORMED_PASSWORD                                         NtStatus = 0xC000006B
	STATUS_PASSWORD_RESTRICTION                                        NtStatus = 0xC000006C
	STATUS_LOGON_FAILURE                                               NtStatus = 0xC000006D
	STATUS_ACCOUNT_RESTRICTION                                         NtStatus = 0xC000006E
	STATUS_INVALID_LOGON_HOURS                                         NtStatus = 0xC000006F
	STATUS_INVALID_WORKSTATION                                         NtStatus = 0xC0000070
	STATUS_PASSWORD_EXPIRED                                            NtStatus = 0xC0000071
	STATUS_ACCOUNT_DISABLED                                            NtStatus = 0xC0000072
	STATUS_NONE_MAPPED                                                 NtStatus = 0xC0000073
	STATUS_TOO_MANY_LUIDS_REQUESTED                                    NtStatus = 0xC0000074
	STATUS_LUIDS_EXHAUSTED                                             NtStatus = 0xC0000075
	STATUS_INVALID_SUB_AUTHORITY                                       NtStatus = 0xC0000076
	STATUS_INVALID_ACL                                                 NtStatus = 0xC0000077
	STATUS_INVALID_SID                                                 NtStatus = 0xC0000078
	STATUS_INVALID_SECURITY_DESCR                                      NtStatus = 0xC0000079
	STATUS_PROCEDURE_NOT_FOUND                                         NtStatus = 0xC000007A
	STATUS_INVALID_IMAGE_FORMAT                                        NtStatus = 0xC000007B
	STATUS_NO_TOKEN                                                    NtStatus = 0xC000007C
	STATUS_BAD_INHERITANCE_ACL                                         NtStatus = 0xC000007D
	STATUS_RANGE_NOT_LOCKED                                            NtStatus = 0xC000007E
	STATUS_DISK_FULL                                                   NtStatus = 0xC000007F
	STATUS_SERVER_DISABLED                                             NtStatus = 0xC0000080
	STATUS_SERVER_NOT_DISABLED                                         NtStatus = 0xC0000081
	STATUS_TOO_MANY_GUIDS_REQUESTED                                    NtStatus = 0xC0000082
	STATUS_GUIDS_EXHAUSTED                                             NtStatus = 0xC0000083
	STATUS_INVALID_ID_AUTHORITY                                        NtStatus = 0xC0000084
	STATUS_AGENTS_EXHAUSTED                                            NtStatus = 0xC0000085
	STATUS_INVALID_VOLUME_LABEL                                        NtStatus = 0xC0000086
	STATUS_SECTION_NOT_EXTENDED                                        NtStatus = 0xC0000087
	STATUS_NOT_MAPPED_DATA                                             NtStatus = 0xC0000088
	STATUS_RESOURCE_DATA_NOT_FOUND                                     NtStatus = 0xC0000089
	STATUS_RESOURCE_TYPE_NOT_FOUND                                     NtStatus = 0xC000008A
	STATUS_RESOURCE_NAME_NOT_FOUND                                     NtStatus = 0xC000008B
	STATUS_ARRAY_BOUNDS_EXCEEDED                                       NtStatus = 0xC000008C
	STATUS_FLOAT_DENORMAL_OPERAND                                      NtStatus = 0xC000008D
	STATUS_FLOAT_DIVIDE_BY_ZERO                                        NtStatus = 0xC000008E
	STATUS_FLOAT_INEXACT_RESULT                                        NtStatus = 0xC000008F
	STATUS_FLOAT_INVALID_OPERATION                                     NtStatus = 0xC0000090
	STATUS_FLOAT_OVERFLOW                                              NtStatus = 0xC0000091
	STATUS_FLOAT_STACK_CHECK                                           NtStatus = 0xC0000092
	STATUS_FLOAT_UNDERFLOW                                             NtStatus = 0xC0000093
	STATUS_INTEGER_DIVIDE_BY_ZERO                                      NtStatus = 0xC0000094
	STATUS_INTEGER_OVERFLOW                                            NtStatus = 0xC0000095
	STATUS_PRIVILEGED_INSTRUCTION                                      NtStatus = 0xC0000096
	STATUS_TOO_MANY_PAGING_FILES                                       NtStatus = 0xC0000097
	STATUS_FILE_INVALID                                                NtStatus = 0xC0000098
	STATUS_ALLOTTED_SPACE_EXCEEDED                                     NtStatus = 0xC0000099
	STATUS_INSUFFICIENT_RESOURCES                                      NtStatus = 0xC000009A
	STATUS_DFS_EXIT_PATH_FOUND                                         NtStatus = 0xC000009B
	STATUS_DEVICE_DATA_ERROR                                           NtStatus = 0xC000009C
	STATUS_DEVICE_NOT_CONNECTED                                        NtStatus = 0xC000009D
	STATUS_FREE_VM_NOT_AT_BASE                                         NtStatus = 0xC000009F
	STATUS_MEMORY_NOT_ALLOCATED                                        NtStatus = 0xC00000A0
	STATUS_WORKING_SET_QUOTA                                           NtStatus = 0xC00000A1
	STATUS_MEDIA_WRITE_PROTECTED                                       NtStatus = 0xC00000A2
	STATUS_DEVICE_NOT_READY                                            NtStatus = 0xC00000A3
	STATUS_INVALID_GROUP_ATTRIBUTES                                    NtStatus = 0xC00000A4
	STATUS_BAD_IMPERSONATION_LEVEL                                     NtStatus = 0xC00000A5
	STATUS_CANT_OPEN_ANONYMOUS                                         NtStatus = 0xC00000A6
	STATUS_BAD_VALIDATION_CLASS                                        NtStatus = 0xC00000A7
	STATUS_BAD_TOKEN_TYPE                                              NtStatus = 0xC00000A8
	STATUS_BAD_MASTER_BOOT_RECORD                                      NtStatus = 0xC00000A9
	STATUS_INSTRUCTION_MISALIGNMENT                                    NtStatus = 0xC00000AA
	STATUS_INSTANCE_NOT_AVAILABLE                                      NtStatus = 0xC00000AB
	STATUS_PIPE_NOT_AVAILABLE                                          NtStatus = 0xC00000AC
	STATUS_INVALID_PIPE_STATE                                          NtStatus = 0xC00000AD
	STATUS_PIPE_BUSY                                                   NtStatus = 0xC00000AE
	STATUS_ILLEGAL_FUNCTION                                            NtStatus = 0xC00000AF
	STATUS_PIPE_DISCONNECTED                                           NtStatus = 0xC00000B0
	STATUS_PIPE_CLOSING                                                NtStatus = 0xC00000B1
	STATUS_PIPE_CONNECTED                                              NtStatus = 0xC00000B2
	STATUS_PIPE_LISTENING                                              NtStatus = 0xC00000B3
	STATUS_INVALID_READ_MODE                                           NtStatus = 0xC00000B4
	STATUS_IO_TIMEOUT                                                  NtStatus = 0xC00000B5
	STATUS_FILE_FORCED_CLOSED                                          NtStatus = 0xC00000B6
	STATUS_PROFILING_NOT_STARTED                                       NtStatus = 0xC00000B7
	STATUS_PROFILING_NOT_STOPPED                                       NtStatus = 0xC00000B8
	STATUS_COULD_NOT_INTERPRET                                         NtStatus = 0xC00000B9
	STATUS_FILE_IS_A_DIRECTORY                                         NtStatus = 0xC00000BA
	STATUS_NOT_SUPPORTED                                               NtStatus = 0xC00000BB
	STATUS_REMOTE_NOT_LISTENING                                        NtStatus = 0xC00000BC
	STATUS_DUPLICATE_NAME                                              NtStatus = 0xC00000BD
	STATUS_BAD_NETWORK_PATH                                            NtStatus = 0xC00000BE
	STATUS_NETWORK_BUSY                                                NtStatus = 0xC00000BF
	STATUS_DEVICE_DOES_NOT_EXIST                                       NtStatus = 0xC00000C0
	STATUS_TOO_MANY_COMMANDS                                           NtStatus = 0xC00000C1
	STATUS_ADAPTER_HARDWARE_ERROR                                      NtStatus = 0xC00000C2
	STATUS_INVALID_NETWORK_RESPONSE                                    NtStatus = 0xC00000C3
	STATUS_UNEXPECTED_NETWORK_ERROR                                    NtStatus = 0xC00000C4
	STATUS_BAD_REMOTE_ADAPTER                                          NtStatus = 0xC00000C5
	STATUS_PRINT_QUEUE_FULL                                            NtStatus = 0xC00000C6
	STATUS_NO_SPOOL_SPACE                                              NtStatus = 0xC00000C7
	STATUS_PRINT_CANCELLED                                             NtStatus = 0xC00000C8
	STATUS_NETWORK_NAME_DELETED                                        NtStatus = 0xC00000C9
	STATUS_NETWORK_ACCESS_DENIED                                       NtStatus = 0xC00000CA
	STATUS_BAD_DEVICE_TYPE                                             NtStatus = 0xC00000CB
	STATUS_BAD_NETWORK_NAME                                            NtStatus = 0xC00000CC
	STATUS_TOO_MANY_NAMES                                              NtStatus = 0xC00000CD
	STATUS_TOO_MANY_SESSIONS                                           NtStatus = 0xC00000CE
	STATUS_SHARING_PAUSED                                              NtStatus = 0xC00000CF
	STATUS_REQUEST_NOT_ACCEPTED                                        NtStatus = 0xC00000D0
	STATUS_REDIRECTOR_PAUSED                                           NtStatus = 0xC00000D1
	STATUS_NET_WRITE_FAULT                                             NtStatus = 0xC00000D2
	STATUS_PROFILING_AT_LIMIT                                          NtStatus = 0xC00000D3
	STATUS_NOT_SAME_DEVICE                                             NtStatus = 0xC00000D4
	STATUS_FILE_RENAMED                                                NtStatus = 0xC00000D5
	STATUS_VIRTUAL_CIRCUIT_CLOSED                                      NtStatus = 0xC00000D6
	STATUS_NO_SECURITY_ON_OBJECT                                       NtStatus = 0xC00000D7
	STATUS_CANT_WAIT                                                   NtStatus = 0xC00000D8
	STATUS_PIPE_EMPTY                                                  NtStatus = 0xC00000D9
	STATUS_CANT_ACCESS_DOMAIN_INFO                                     NtStatus = 0xC00000DA
	STATUS_CANT_TERMINATE_SELF                                         NtStatus = 0xC00000DB
	STATUS_INVALID_SERVER_STATE                                        NtStatus = 0xC00000DC
	STATUS_INVALID_DOMAIN_STATE                                        NtStatus = 0xC00000DD
	STATUS_INVALID_DOMAIN_ROLE                                         NtStatus = 0xC00000DE
	STATUS_NO_SUCH_DOMAIN                                              NtStatus = 0xC00000DF
	STATUS_DOMAIN_EXISTS                                               NtStatus = 0xC00000E0
	STATUS_DOMAIN_LIMIT_EXCEEDED                                       NtStatus = 0xC00000E1
	STATUS_OPLOCK_NOT_GRANTED                                          NtStatus = 0xC00000E2
	STATUS_INVALID_OPLOCK_PROTOCOL                                     NtStatus = 0xC00000E3
	STATUS_INTERNAL_DB_CORRUPTION                                      NtStatus = 0xC00000E4
	STATUS_INTERNAL_ERROR                                              NtStatus = 0xC00000E5
	STATUS_GENERIC_NOT_MAPPED                                          NtStatus = 0xC00000E6
	STATUS_BAD_DESCRIPTOR_FORMAT                                       NtStatus = 0xC00000E7
	STATUS_INVALID_USER_BUFFER                                         NtStatus = 0xC00000E8
	STATUS_UNEXPECTED_IO_ERROR                                         NtStatus = 0xC00000E9
	STATUS_UNEXPECTED_MM_CREATE_ERR                                    NtStatus = 0xC00000EA
	STATUS_UNEXPECTED_MM_MAP_ERROR                                     NtStatus = 0xC00000EB
	STATUS_UNEXPECTED_MM_EXTEND_ERR                                    NtStatus = 0xC00000EC
	STATUS_NOT_LOGON_PROCESS                                           NtStatus = 0xC00000ED
	STATUS_LOGON_SESSION_EXISTS                                        NtStatus = 0xC00000EE
	STATUS_INVALID_PARAMETER_1                                         NtStatus = 0xC00000EF
	STATUS_INVALID_PARAMETER_2                                         NtStatus = 0xC00000F0
	STATUS_INVALID_PARAMETER_3                                         NtStatus = 0xC00000F1
	STATUS_INVALID_PARAMETER_4                                         NtStatus = 0xC00000F2
	STATUS_INVALID_PARAMETER_5                                         NtStatus = 0xC00000F3
	STATUS_INVALID_PARAMETER_6                                         NtStatus = 0xC00000F4
	STATUS_INVALID_PARAMETER_7                                         NtStatus = 0xC00000F5
	STATUS_INVALID_PARAMETER_8                                         NtStatus = 0xC00000F6
	STATUS_INVALID_PARAMETER_9                                         NtStatus = 0xC00000F7
	STATUS_INVALID_PARAMETER_10                                        NtStatus = 0xC00000F8
	STATUS_INVALID_PARAMETER_11                                        NtStatus = 0xC00000F9
	STATUS_INVALID_PARAMETER_12                                        NtStatus = 0xC00000FA
	STATUS_REDIRECTOR_NOT_STARTED                                      NtStatus = 0xC00000FB
	STATUS_REDIRECTOR_STARTED                                          NtStatus = 0xC00000FC
	STATUS_STACK_OVERFLOW                                              NtStatus = 0xC00000FD
	STATUS_NO_SUCH_PACKAGE                                             NtStatus = 0xC00000FE
	STATUS_BAD_FUNCTION_TABLE                                          NtStatus = 0xC00000FF
	STATUS_VARIABLE_NOT_FOUND                                          NtStatus = 0xC0000100
	STATUS_DIRECTORY_NOT_EMPTY                                         NtStatus = 0xC0000101
	STATUS_FILE_CORRUPT_ERROR                                          NtStatus = 0xC0000102
	STATUS_NOT_A_DIRECTORY                                             NtStatus = 0xC0000103
	STATUS_BAD_LOGON_SESSION_STATE                                     NtStatus = 0xC0000104
	STATUS_LOGON_SESSION_COLLISION                                     NtStatus = 0xC0000105
	STATUS_NAME_TOO_LONG                                               NtStatus = 0xC0000106
	STATUS_FILES_OPEN                                                  NtStatus = 0xC0000107
	STATUS_CONNECTION_IN_USE                                           NtStatus = 0xC0000108
	STATUS_MESSAGE_NOT_FOUND                                           NtStatus = 0xC0000109
	STATUS_PROCESS_IS_TERMINATING                                      NtStatus = 0xC000010A
	STATUS_INVALID_LOGON_TYPE                                          NtStatus = 0xC000010B
	STATUS_NO_GUID_TRANSLATION                                         NtStatus = 0xC000010C
	STATUS_CANNOT_IMPERSONATE                                          NtStatus = 0xC000010D
	STATUS_IMAGE_ALREADY_LOADED                                        NtStatus = 0xC000010E
	STATUS_NO_LDT                                                      NtStatus = 0xC0000117
	STATUS_INVALID_LDT_SIZE                                            NtStatus = 0xC0000118
	STATUS_INVALID_LDT_OFFSET                                          NtStatus = 0xC0000119
	STATUS_INVALID_LDT_DESCRIPTOR                                      NtStatus = 0xC000011A
	STATUS_INVALID_IMAGE_NE_FORMAT                                     NtStatus = 0xC000011B
	STATUS_RXACT_INVALID_STATE                                         NtStatus = 0xC000011C
	STATUS_RXACT_COMMIT_FAILURE                                        NtStatus = 0xC000011D
	STATUS_MAPPED_FILE_SIZE_ZERO                                       NtStatus = 0xC000011E
	STATUS_TOO_MANY_OPENED_FILES                                       NtStatus = 0xC000011F
	STATUS_CANCELLED                                                   NtStatus = 0xC0000120
	STATUS_CANNOT_DELETE                                               NtStatus = 0xC0000121
	STATUS_INVALID_COMPUTER_NAME                                       NtStatus = 0xC0000122
	STATUS_FILE_DELETED                                                NtStatus = 0xC0000123
	STATUS_SPECIAL_ACCOUNT                                             NtStatus = 0xC0000124
	STATUS_SPECIAL_GROUP                                               NtStatus = 0xC0000125
	STATUS_SPECIAL_USER                                                NtStatus = 0xC0000126
	STATUS_MEMBERS_PRIMARY_GROUP                                       NtStatus = 0xC0000127
	STATUS_FILE_CLOSED                                                 NtStatus = 0xC0000128
	STATUS_TOO_MANY_THREADS                                            NtStatus = 0xC0000129
	STATUS_THREAD_NOT_IN_PROCESS                                       NtStatus = 0xC000012A
	STATUS_TOKEN_ALREADY_IN_USE                                        NtStatus = 0xC000012B
	STATUS_PAGEFILE_QUOTA_EXCEEDED                                     NtStatus = 0xC000012C
	STATUS_COMMITMENT_LIMIT                                            NtStatus = 0xC000012D
	STATUS_INVALID_IMAGE_LE_FORMAT                                     NtStatus = 0xC000012E
	STATUS_INVALID_IMAGE_NOT_MZ                                        NtStatus = 0xC000012F
	STATUS_INVALID_IMAGE_PROTECT                                       NtStatus = 0xC0000130
	STATUS_INVALID_IMAGE_WIN_16                                        NtStatus = 0xC0000131
	STATUS_LOGON_SERVER_CONFLICT                                       NtStatus = 0xC0000132
	STATUS_TIME_DIFFERENCE_AT_DC                                       NtStatus = 0xC0000133
	STATUS_SYNCHRONIZATION_REQUIRED                                    NtStatus = 0xC0000134
	STATUS_DLL_NOT_FOUND                                               NtStatus = 0xC0000135
	STATUS_OPEN_FAILED                                                 NtStatus = 0xC0000136
	STATUS_IO_PRIVILEGE_FAILED                                         NtStatus = 0xC0000137
	STATUS_ORDINAL_NOT_FOUND                                           NtStatus = 0xC0000138
	STATUS_ENTRYPOINT_NOT_FOUND                                        NtStatus = 0xC0000139
	STATUS_CONTROL_C_EXIT                                              NtStatus = 0xC000013A
	STATUS_LOCAL_DISCONNECT                                            NtStatus = 0xC000013B
	STATUS_REMOTE_DISCONNECT                                           NtStatus = 0xC000013C
	STATUS_REMOTE_RESOURCES                                            NtStatus = 0xC000013D
	STATUS_LINK_FAILED                                                 NtStatus = 0xC000013E
	STATUS_LINK_TIMEOUT                                                NtStatus = 0xC000013F
	STATUS_INVALID_CONNECTION                                          NtStatus = 0xC0000140
	STATUS_INVALID_ADDRESS                                             NtStatus = 0xC0000141
	STATUS_DLL_INIT_FAILED                                             NtStatus = 0xC0000142
	STATUS_MISSING_SYSTEMFILE                                          NtStatus = 0xC0000143
	STATUS_UNHANDLED_EXCEPTION                                         NtStatus = 0xC0000144
	STATUS_APP_INIT_FAILURE                                            NtStatus = 0xC0000145
	STATUS_PAGEFILE_CREATE_FAILED                                      NtStatus = 0xC0000146
	STATUS_NO_PAGEFILE                                                 NtStatus = 0xC0000147
	STATUS_INVALID_LEVEL                                               NtStatus = 0xC0000148
	STATUS_WRONG_PASSWORD_CORE                                         NtStatus = 0xC0000149
	STATUS_ILLEGAL_FLOAT_CONTEXT                                       NtStatus = 0xC000014A
	STATUS_PIPE_BROKEN                                                 NtStatus = 0xC000014B
	STATUS_REGISTRY_CORRUPT                                            NtStatus = 0xC000014C
	STATUS_REGISTRY_IO_FAILED                                          NtStatus = 0xC000014D
	STATUS_NO_EVENT_PAIR                                               NtStatus = 0xC000014E
	STATUS_UNRECOGNIZED_VOLUME                                         NtStatus = 0xC000014F
	STATUS_SERIAL_NO_DEVICE_INITED                                     NtStatus = 0xC0000150
	STATUS_NO_SUCH_ALIAS                                               NtStatus = 0xC0000151
	STATUS_MEMBER_NOT_IN_ALIAS                                         NtStatus = 0xC0000152
	STATUS_MEMBER_IN_ALIAS                                             NtStatus = 0xC0000153
	STATUS_ALIAS_EXISTS                                                NtStatus = 0xC0000154
	STATUS_LOGON_NOT_GRANTED                                           NtStatus = 0xC0000155
	STATUS_TOO_MANY_SECRETS                                            NtStatus = 0xC0000156
	STATUS_SECRET_TOO_LONG                                             NtStatus = 0xC0000157
	STATUS_INTERNAL_DB_ERROR                                           NtStatus = 0xC0000158
	STATUS_FULLSCREEN_MODE                                             NtStatus = 0xC0000159
	STATUS_TOO_MANY_CONTEXT_IDS                                        NtStatus = 0xC000015A
	STATUS_LOGON_TYPE_NOT_GRANTED                                      NtStatus = 0xC000015B
	STATUS_NOT_REGISTRY_FILE                                           NtStatus = 0xC000015C
	STATUS_NT_CROSS_ENCRYPTION_REQUIRED                                NtStatus = 0xC000015D
	STATUS_DOMAIN_CTRLR_CONFIG_ERROR                                   NtStatus = 0xC000015E
	STATUS_FT_MISSING_MEMBER                                           NtStatus = 0xC000015F
	STATUS_ILL_FORMED_SERVICE_ENTRY                                    NtStatus = 0xC0000160
	STATUS_ILLEGAL_CHARACTER                                           NtStatus = 0xC0000161
	STATUS_UNMAPPABLE_CHARACTER                                        NtStatus = 0xC0000162
	STATUS_UNDEFINED_CHARACTER                                         NtStatus = 0xC0000163
	STATUS_FLOPPY_VOLUME                                               NtStatus = 0xC0000164
	STATUS_FLOPPY_ID_MARK_NOT_FOUND                                    NtStatus = 0xC0000165
	STATUS_FLOPPY_WRONG_CYLINDER                                       NtStatus = 0xC0000166
	STATUS_FLOPPY_UNKNOWN_ERROR                                        NtStatus = 0xC0000167
	STATUS_FLOPPY_BAD_REGISTERS                                        NtStatus = 0xC0000168
	STATUS_DISK_RECALIBRATE_FAILED                                     NtStatus = 0xC0000169
	STATUS_DISK_OPERATION_FAILED                                       NtStatus = 0xC000016A
	STATUS_DISK_RESET_FAILED                                           NtStatus = 0xC000016B
	STATUS_SHARED_IRQ_BUSY                                             NtStatus = 0xC000016C
	STATUS_FT_ORPHANING                                                NtStatus = 0xC000016D
	STATUS_BIOS_FAILED_TO_CONNECT_INTERRUPT                            NtStatus = 0xC000016E
	STATUS_PARTITION_FAILURE                                           NtStatus = 0xC0000172
	STATUS_INVALID_BLOCK_LENGTH                                        NtStatus = 0xC0000173
	STATUS_DEVICE_NOT_PARTITIONED                                      NtStatus = 0xC0000174
	STATUS_UNABLE_TO_LOCK_MEDIA                                        NtStatus = 0xC0000175
	STATUS_UNABLE_TO_UNLOAD_MEDIA                                      NtStatus = 0xC0000176
	STATUS_EOM_OVERFLOW                                                NtStatus = 0xC0000177
	STATUS_NO_MEDIA                                                    NtStatus = 0xC0000178
	STATUS_NO_SUCH_MEMBER                                              NtStatus = 0xC000017A
	STATUS_INVALID_MEMBER                                              NtStatus = 0xC000017B
	STATUS_KEY_DELETED                                                 NtStatus = 0xC000017C
	STATUS_NO_LOG_SPACE                                                NtStatus = 0xC000017D
	STATUS_TOO_MANY_SIDS                                               NtStatus = 0xC000017E
	STATUS_LM_CROSS_ENCRYPTION_REQUIRED                                NtStatus = 0xC000017F
	STATUS_KEY_HAS_CHILDREN                                            NtStatus = 0xC0000180
	STATUS_CHILD_MUST_BE_VOLATILE                                      NtStatus = 0xC0000181
	STATUS_DEVICE_CONFIGURATION_ERROR                                  NtStatus = 0xC0000182
	STATUS_DRIVER_INTERNAL_ERROR                                       NtStatus = 0xC0000183
	STATUS_INVALID_DEVICE_STATE                                        NtStatus = 0xC0000184
	STATUS_IO_DEVICE_ERROR                                             NtStatus = 0xC0000185
	STATUS_DEVICE_PROTOCOL_ERROR                                       NtStatus = 0xC0000186
	STATUS_BACKUP_CONTROLLER                                           NtStatus = 0xC0000187
	STATUS_LOG_FILE_FULL                                               NtStatus = 0xC0000188
	STATUS_TOO_LATE                                                    NtStatus = 0xC0000189
	STATUS_NO_TRUST_LSA_SECRET                                         NtStatus = 0xC000018A
	STATUS_NO_TRUST_SAM_ACCOUNT                                        NtStatus = 0xC000018B
	STATUS_TRUSTED_DOMAIN_FAILURE                                      NtStatus = 0xC000018C
	STATUS_TRUSTED_RELATIONSHIP_FAILURE                                NtStatus = 0xC000018D
	STATUS_EVENTLOG_FILE_CORRUPT                                       NtStatus = 0xC000018E
	STATUS_EVENTLOG_CANT_START                                         NtStatus = 0xC000018F
	STATUS_TRUST_FAILURE                                               NtStatus = 0xC0000190
	STATUS_MUTANT_LIMIT_EXCEEDED                                       NtStatus = 0xC0000191
	STATUS_NETLOGON_NOT_STARTED                                        NtStatus = 0xC0000192
	STATUS_ACCOUNT_EXPIRED                                             NtStatus = 0xC0000193
	STATUS_POSSIBLE_DEADLOCK                                           NtStatus = 0xC0000194
	STATUS_NETWORK_CREDENTIAL_CONFLICT                                 NtStatus = 0xC0000195
	STATUS_REMOTE_SESSION_LIMIT                                        NtStatus = 0xC0000196
	STATUS_EVENTLOG_FILE_CHANGED                                       NtStatus = 0xC0000197
	STATUS_NOLOGON_INTERDOMAIN_TRUST_ACCOUNT                           NtStatus = 0xC0000198
	STATUS_NOLOGON_WORKSTATION_TRUST_ACCOUNT                           NtStatus = 0xC0000199
	STATUS_NOLOGON_SERVER_TRUST_ACCOUNT                                NtStatus = 0xC000019A
	STATUS_DOMAIN_TRUST_INCONSISTENT                                   NtStatus = 0xC000019B
	STATUS_FS_DRIVER_REQUIRED                                          NtStatus = 0xC000019C
	STATUS_IMAGE_ALREADY_LOADED_AS_DLL                                 NtStatus = 0xC000019D
	STATUS_INCOMPATIBLE_WITH_GLOBAL_SHORT_NAME_REGISTRY_SETTING        NtStatus = 0xC000019E
	STATUS_SHORT_NAMES_NOT_ENABLED_ON_VOLUME                           NtStatus = 0xC000019F
	STATUS_SECURITY_STREAM_IS_INCONSISTENT                             NtStatus = 0xC00001A0
	STATUS_INVALID_LOCK_RANGE                                          NtStatus = 0xC00001A1
	STATUS_INVALID_ACE_CONDITION                                       NtStatus = 0xC00001A2
	STATUS_IMAGE_SUBSYSTEM_NOT_PRESENT                                 NtStatus = 0xC00001A3
	STATUS_NOTIFICATION_GUID_ALREADY_DEFINED                           NtStatus = 0xC00001A4
	STATUS_NETWORK_OPEN_RESTRICTION                                    NtStatus = 0xC0000201
	STATUS_NO_USER_SESSION_KEY                                         NtStatus = 0xC0000202
	STATUS_USER_SESSION_DELETED                                        NtStatus = 0xC0000203
	STATUS_RESOURCE_LANG_NOT_FOUND                                     NtStatus = 0xC0000204
	STATUS_INSUFF_SERVER_RESOURCES                                     NtStatus = 0xC0000205
	STATUS_INVALID_BUFFER_SIZE                                         NtStatus = 0xC0000206
	STATUS_INVALID_ADDRESS_COMPONENT                                   NtStatus = 0xC0000207
	STATUS_INVALID_ADDRESS_WILDCARD                                    NtStatus = 0xC0000208
	STATUS_TOO_MANY_ADDRESSES                                          NtStatus = 0xC0000209
	STATUS_ADDRESS_ALREADY_EXISTS                                      NtStatus = 0xC000020A
	STATUS_ADDRESS_CLOSED                                              NtStatus = 0xC000020B
	STATUS_CONNECTION_DISCONNECTED                                     NtStatus = 0xC000020C
	STATUS_CONNECTION_RESET                                            NtStatus = 0xC000020D
	STATUS_TOO_MANY_NODES                                              NtStatus = 0xC000020E
	STATUS_TRANSACTION_ABORTED                                         NtStatus = 0xC000020F
	STATUS_TRANSACTION_TIMED_OUT                                       NtStatus = 0xC0000210
	STATUS_TRANSACTION_NO_RELEASE                                      NtStatus = 0xC0000211
	STATUS_TRANSACTION_NO_MATCH                                        NtStatus = 0xC0000212
	STATUS_TRANSACTION_RESPONDED                                       NtStatus = 0xC0000213
	STATUS_TRANSACTION_INVALID_ID                                      NtStatus = 0xC0000214
	STATUS_TRANSACTION_INVALID_TYPE                                    NtStatus = 0xC0000215
	STATUS_NOT_SERVER_SESSION                                          NtStatus = 0xC0000216
	STATUS_NOT_CLIENT_SESSION                                          NtStatus = 0xC0000217
	STATUS_CANNOT_LOAD_REGISTRY_FILE                                   NtStatus = 0xC0000218
	STATUS_DEBUG_ATTACH_FAILED                                         NtStatus = 0xC0000219
	STATUS_SYSTEM_PROCESS_TERMINATED                                   NtStatus = 0xC000021A
	STATUS_DATA_NOT_ACCEPTED                                           NtStatus = 0xC000021B
	STATUS_NO_BROWSER_SERVERS_FOUND                                    NtStatus = 0xC000021C
	STATUS_VDM_HARD_ERROR                                              NtStatus = 0xC000021D
	STATUS_DRIVER_CANCEL_TIMEOUT                                       NtStatus = 0xC000021E
	STATUS_REPLY_MESSAGE_MISMATCH                                      NtStatus = 0xC000021F
	STATUS_MAPPED_ALIGNMENT                                            NtStatus = 0xC0000220
	STATUS_IMAGE_CHECKSUM_MISMATCH                                     NtStatus = 0xC0000221
	STATUS_LOST_WRITEBEHIND_DATA                                       NtStatus = 0xC0000222
	STATUS_CLIENT_SERVER_PARAMETERS_INVALID                            NtStatus = 0xC0000223
	STATUS_PASSWORD_MUST_CHANGE                                        NtStatus = 0xC0000224
	STATUS_NOT_FOUND                                                   NtStatus = 0xC0000225
	STATUS_NOT_TINY_STREAM                                             NtStatus = 0xC0000226
	STATUS_RECOVERY_FAILURE                                            NtStatus = 0xC0000227
	STATUS_STACK_OVERFLOW_READ                                         NtStatus = 0xC0000228
	STATUS_FAIL_CHECK                                                  NtStatus = 0xC0000229
	STATUS_DUPLICATE_OBJECTID                                          NtStatus = 0xC000022A
	STATUS_OBJECTID_EXISTS                                             NtStatus = 0xC000022B
	STATUS_CONVERT_TO_LARGE                                            NtStatus = 0xC000022C
	STATUS_RETRY                                                       NtStatus = 0xC000022D
	STATUS_FOUND_OUT_OF_SCOPE                                          NtStatus = 0xC000022E
	STATUS_ALLOCATE_BUCKET                                             NtStatus = 0xC000022F
	STATUS_PROPSET_NOT_FOUND                                           NtStatus = 0xC0000230
	STATUS_MARSHALL_OVERFLOW                                           NtStatus = 0xC0000231
	STATUS_INVALID_VARIANT                                             NtStatus = 0xC0000232
	STATUS_DOMAIN_CONTROLLER_NOT_FOUND                                 NtStatus = 0xC0000233
	STATUS_ACCOUNT_LOCKED_OUT                                          NtStatus = 0xC0000234
	STATUS_HANDLE_NOT_CLOSABLE                                         NtStatus = 0xC0000235
	STATUS_CONNECTION_REFUSED                                          NtStatus = 0xC0000236
	STATUS_GRACEFUL_DISCONNECT                                         NtStatus = 0xC0000237
	STATUS_ADDRESS_ALREADY_ASSOCIATED                                  NtStatus = 0xC0000238
	STATUS_ADDRESS_NOT_ASSOCIATED                                      NtStatus = 0xC0000239
	STATUS_CONNECTION_INVALID                                          NtStatus = 0xC000023A
	STATUS_CONNECTION_ACTIVE                                           NtStatus = 0xC000023B
	STATUS_NETWORK_UNREACHABLE                                         NtStatus = 0xC000023C
	STATUS_HOST_UNREACHABLE                                            NtStatus = 0xC000023D
	STATUS_PROTOCOL_UNREACHABLE                                        NtStatus = 0xC000023E
	STATUS_PORT_UNREACHABLE                                            NtStatus = 0xC000023F
	STATUS_REQUEST_ABORTED                                             NtStatus = 0xC0000240
	STATUS_CONNECTION_ABORTED                                          NtStatus = 0xC0000241
	STATUS_BAD_COMPRESSION_BUFFER                                      NtStatus = 0xC0000242
	STATUS_USER_MAPPED_FILE                                            NtStatus = 0xC0000243
	STATUS_AUDIT_FAILED                                                NtStatus = 0xC0000244
	STATUS_TIMER_RESOLUTION_NOT_SET                                    NtStatus = 0xC0000245
	STATUS_CONNECTION_COUNT_LIMIT                                      NtStatus = 0xC0000246
	STATUS_LOGIN_TIME_RESTRICTION                                      NtStatus = 0xC0000247
	STATUS_LOGIN_WKSTA_RESTRICTION                                     NtStatus = 0xC0000248
	STATUS_IMAGE_MP_UP_MISMATCH                                        NtStatus = 0xC0000249
	STATUS_INSUFFICIENT_LOGON_INFO                                     NtStatus = 0xC0000250
	STATUS_BAD_DLL_ENTRYPOINT                                          NtStatus = 0xC0000251
	STATUS_BAD_SERVICE_ENTRYPOINT                                      NtStatus = 0xC0000252
	STATUS_LPC_REPLY_LOST                                              NtStatus = 0xC0000253
	STATUS_IP_ADDRESS_CONFLICT1                                        NtStatus = 0xC0000254
	STATUS_IP_ADDRESS_CONFLICT2                                        NtStatus = 0xC0000255
	STATUS_REGISTRY_QUOTA_LIMIT                                        NtStatus = 0xC0000256
	STATUS_PATH_NOT_COVERED                                            NtStatus = 0xC0000257
	STATUS_NO_CALLBACK_ACTIVE                                          NtStatus = 0xC0000258
	STATUS_LICENSE_QUOTA_EXCEEDED                                      NtStatus = 0xC0000259
	STATUS_PWD_TOO_SHORT                                               NtStatus = 0xC000025A
	STATUS_PWD_TOO_RECENT                                              NtStatus = 0xC000025B
	STATUS_PWD_HISTORY_CONFLICT                                        NtStatus = 0xC000025C
	STATUS_PLUGPLAY_NO_DEVICE                                          NtStatus = 0xC000025E
	STATUS_UNSUPPORTED_COMPRESSION                                     NtStatus = 0xC000025F
	STATUS_INVALID_HW_PROFILE                                          NtStatus = 0xC0000260
	STATUS_INVALID_PLUGPLAY_DEVICE_PATH                                NtStatus = 0xC0000261
	STATUS_DRIVER_ORDINAL_NOT_FOUND                                    NtStatus = 0xC0000262
	STATUS_DRIVER_ENTRYPOINT_NOT_FOUND                                 NtStatus = 0xC0000263
	STATUS_RESOURCE_NOT_OWNED                                          NtStatus = 0xC0000264
	STATUS_TOO_MANY_LINKS                                              NtStatus = 0xC0000265
	STATUS_QUOTA_LIST_INCONSISTENT                                     NtStatus = 0xC0000266
	STATUS_FILE_IS_OFFLINE                                             NtStatus = 0xC0000267
	STATUS_EVALUATION_EXPIRATION                                       NtStatus = 0xC0000268
	STATUS_ILLEGAL_DLL_RELOCATION                                      NtStatus = 0xC0000269
	STATUS_LICENSE_VIOLATION                                           NtStatus = 0xC000026A
	STATUS_DLL_INIT_FAILED_LOGOFF                                      NtStatus = 0xC000026B
	STATUS_DRIVER_UNABLE_TO_LOAD                                       NtStatus = 0xC000026C
	STATUS_DFS_UNAVAILABLE                                             NtStatus = 0xC000026D
	STATUS_VOLUME_DISMOUNTED                                           NtStatus = 0xC000026E
	STATUS_WX86_INTERNAL_ERROR                                         NtStatus = 0xC000026F
	STATUS_WX86_FLOAT_STACK_CHECK                                      NtStatus = 0xC0000270
	STATUS_VALIDATE_CONTINUE                                           NtStatus = 0xC0000271
	STATUS_NO_MATCH                                                    NtStatus = 0xC0000272
	STATUS_NO_MORE_MATCHES                                             NtStatus = 0xC0000273
	STATUS_NOT_A_REPARSE_POINT                                         NtStatus = 0xC0000275
	STATUS_IO_REPARSE_TAG_INVALID                                      NtStatus = 0xC0000276
	STATUS_IO_REPARSE_TAG_MISMATCH                                     NtStatus = 0xC0000277
	STATUS_IO_REPARSE_DATA_INVALID                                     NtStatus = 0xC0000278
	STATUS_IO_REPARSE_TAG_NOT_HANDLED                                  NtStatus = 0xC0000279
	STATUS_REPARSE_POINT_NOT_RESOLVED                                  NtStatus = 0xC0000280
	STATUS_DIRECTORY_IS_A_REPARSE_POINT                                NtStatus = 0xC0000281
	STATUS_RANGE_LIST_CONFLICT                                         NtStatus = 0xC0000282
	STATUS_SOURCE_ELEMENT_EMPTY                                        NtStatus = 0xC0000283
	STATUS_DESTINATION_ELEMENT_FULL                                    NtStatus = 0xC0000284
	STATUS_ILLEGAL_ELEMENT_ADDRESS                                     NtStatus = 0xC0000285
	STATUS_MAGAZINE_NOT_PRESENT                                        NtStatus = 0xC0000286
	STATUS_REINITIALIZATION_NEEDED                                     NtStatus = 0xC0000287
	STATUS_ENCRYPTION_FAILED                                           NtStatus = 0xC000028A
	STATUS_DECRYPTION_FAILED                                           NtStatus = 0xC000028B
	STATUS_RANGE_NOT_FOUND                                             NtStatus = 0xC000028C
	STATUS_NO_RECOVERY_POLICY                                          NtStatus = 0xC000028D
	STATUS_NO_EFS                                                      NtStatus = 0xC000028E
	STATUS_WRONG_EFS                                                   NtStatus = 0xC000028F
	STATUS_NO_USER_KEYS                                                NtStatus = 0xC0000290
	STATUS_FILE_NOT_ENCRYPTED                                          NtStatus = 0xC0000291
	STATUS_NOT_EXPORT_FORMAT                                           NtStatus = 0xC0000292
	STATUS_FILE_ENCRYPTED                                              NtStatus = 0xC0000293
	STATUS_WMI_GUID_NOT_FOUND                                          NtStatus = 0xC0000295
	STATUS_WMI_INSTANCE_NOT_FOUND                                      NtStatus = 0xC0000296
	STATUS_WMI_ITEMID_NOT_FOUND                                        NtStatus = 0xC0000297
	STATUS_WMI_TRY_AGAIN                                               NtStatus = 0xC0000298
	STATUS_SHARED_POLICY                                               NtStatus = 0xC0000299
	STATUS_POLICY_OBJECT_NOT_FOUND                                     NtStatus = 0xC000029A
	STATUS_POLICY_ONLY_IN_DS                                           NtStatus = 0xC000029B
	STATUS_VOLUME_NOT_UPGRADED                                         NtStatus = 0xC000029C
	STATUS_REMOTE_STORAGE_NOT_ACTIVE                                   NtStatus = 0xC000029D
	STATUS_REMOTE_STORAGE_MEDIA_ERROR                                  NtStatus = 0xC000029E
	STATUS_NO_TRACKING_SERVICE                                         NtStatus = 0xC000029F
	STATUS_SERVER_SID_MISMATCH                                         NtStatus = 0xC00002A0
	STATUS_DS_NO_ATTRIBUTE_OR_VALUE                                    NtStatus = 0xC00002A1
	STATUS_DS_INVALID_ATTRIBUTE_SYNTAX                                 NtStatus = 0xC00002A2
	STATUS_DS_ATTRIBUTE_TYPE_UNDEFINED                                 NtStatus = 0xC00002A3
	STATUS_DS_ATTRIBUTE_OR_VALUE_EXISTS                                NtStatus = 0xC00002A4
	STATUS_DS_BUSY                                                     NtStatus = 0xC00002A5
	STATUS_DS_UNAVAILABLE                                              NtStatus = 0xC00002A6
	STATUS_DS_NO_RIDS_ALLOCATED                                        NtStatus = 0xC00002A7
	STATUS_DS_NO_MORE_RIDS                                             NtStatus = 0xC00002A8
	STATUS_DS_INCORRECT_ROLE_OWNER                                     NtStatus = 0xC00002A9
	STATUS_DS_RIDMGR_INIT_ERROR                                        NtStatus = 0xC00002AA
	STATUS_DS_OBJ_CLASS_VIOLATION                                      NtStatus = 0xC00002AB
	STATUS_DS_CANT_ON_NON_LEAF                                         NtStatus = 0xC00002AC
	STATUS_DS_CANT_ON_RDN                                              NtStatus = 0xC00002AD
	STATUS_DS_CANT_MOD_OBJ_CLASS                                       NtStatus = 0xC00002AE
	STATUS_DS_CROSS_DOM_MOVE_FAILED                                    NtStatus = 0xC00002AF
	STATUS_DS_GC_NOT_AVAILABLE                                         NtStatus = 0xC00002B0
	STATUS_DIRECTORY_SERVICE_REQUIRED                                  NtStatus = 0xC00002B1
	STATUS_REPARSE_ATTRIBUTE_CONFLICT                                  NtStatus = 0xC00002B2
	STATUS_CANT_ENABLE_DENY_ONLY                                       NtStatus = 0xC00002B3
	STATUS_FLOAT_MULTIPLE_FAULTS                                       NtStatus = 0xC00002B4
	STATUS_FLOAT_MULTIPLE_TRAPS                                        NtStatus = 0xC00002B5
	STATUS_DEVICE_REMOVED                                              NtStatus = 0xC00002B6
	STATUS_JOURNAL_DELETE_IN_PROGRESS                                  NtStatus = 0xC00002B7
	STATUS_JOURNAL_NOT_ACTIVE                                          NtStatus = 0xC00002B8
	STATUS_NOINTERFACE                                                 NtStatus = 0xC00002B9
	STATUS_DS_ADMIN_LIMIT_EXCEEDED                                     NtStatus = 0xC00002C1
	STATUS_DRIVER_FAILED_SLEEP                                         NtStatus = 0xC00002C2
	STATUS_MUTUAL_AUTHENTICATION_FAILED                                NtStatus = 0xC00002C3
	STATUS_CORRUPT_SYSTEM_FILE                                         NtStatus = 0xC00002C4
	STATUS_DATATYPE_MISALIGNMENT_ERROR                                 NtStatus = 0xC00002C5
	STATUS_WMI_READ_ONLY                                               NtStatus = 0xC00002C6
	STATUS_WMI_SET_FAILURE                                             NtStatus = 0xC00002C7
	STATUS_COMMITMENT_MINIMUM                                          NtStatus = 0xC00002C8
	STATUS_REG_NAT_CONSUMPTION                                         NtStatus = 0xC00002C9
	STATUS_TRANSPORT_FULL                                              NtStatus = 0xC00002CA
	STATUS_DS_SAM_INIT_FAILURE                                         NtStatus = 0xC00002CB
	STATUS_ONLY_IF_CONNECTED                                           NtStatus = 0xC00002CC
	STATUS_DS_SENSITIVE_GROUP_VIOLATION                                NtStatus = 0xC00002CD
	STATUS_PNP_RESTART_ENUMERATION                                     NtStatus = 0xC00002CE
	STATUS_JOURNAL_ENTRY_DELETED                                       NtStatus = 0xC00002CF
	STATUS_DS_CANT_MOD_PRIMARYGROUPID                                  NtStatus = 0xC00002D0
	STATUS_SYSTEM_IMAGE_BAD_SIGNATURE                                  NtStatus = 0xC00002D1
	STATUS_PNP_REBOOT_REQUIRED                                         NtStatus = 0xC00002D2
	STATUS_POWER_STATE_INVALID                                         NtStatus = 0xC00002D3
	STATUS_DS_INVALID_GROUP_TYPE                                       NtStatus = 0xC00002D4
	STATUS_DS_NO_NEST_GLOBALGROUP_IN_MIXEDDOMAIN                       NtStatus = 0xC00002D5
	STATUS_DS_NO_NEST_LOCALGROUP_IN_MIXEDDOMAIN                        NtStatus = 0xC00002D6
	STATUS_DS_GLOBAL_CANT_HAVE_LOCAL_MEMBER                            NtStatus = 0xC00002D7
	STATUS_DS_GLOBAL_CANT_HAVE_UNIVERSAL_MEMBER                        NtStatus = 0xC00002D8
	STATUS_DS_UNIVERSAL_CANT_HAVE_LOCAL_MEMBER                         NtStatus = 0xC00002D9
	STATUS_DS_GLOBAL_CANT_HAVE_CROSSDOMAIN_MEMBER                      NtStatus = 0xC00002DA
	STATUS_DS_LOCAL_CANT_HAVE_CROSSDOMAIN_LOCAL_MEMBER                 NtStatus = 0xC00002DB
	STATUS_DS_HAVE_PRIMARY_MEMBERS                                     NtStatus = 0xC00002DC
	STATUS_WMI_NOT_SUPPORTED                                           NtStatus = 0xC00002DD
	STATUS_INSUFFICIENT_POWER                                          NtStatus = 0xC00002DE
	STATUS_SAM_NEED_BOOTKEY_PASSWORD                                   NtStatus = 0xC00002DF
	STATUS_SAM_NEED_BOOTKEY_FLOPPY                                     NtStatus = 0xC00002E0
	STATUS_DS_CANT_START                                               NtStatus = 0xC00002E1
	STATUS_DS_INIT_FAILURE                                             NtStatus = 0xC00002E2
	STATUS_SAM_INIT_FAILURE                                            NtStatus = 0xC00002E3
	STATUS_DS_GC_REQUIRED                                              NtStatus = 0xC00002E4
	STATUS_DS_LOCAL_MEMBER_OF_LOCAL_ONLY                               NtStatus = 0xC00002E5
	STATUS_DS_NO_FPO_IN_UNIVERSAL_GROUPS                               NtStatus = 0xC00002E6
	STATUS_DS_MACHINE_ACCOUNT_QUOTA_EXCEEDED                           NtStatus = 0xC00002E7
	STATUS_CURRENT_DOMAIN_NOT_ALLOWED                                  NtStatus = 0xC00002E9
	STATUS_CANNOT_MAKE                                                 NtStatus = 0xC00002EA
	STATUS_SYSTEM_SHUTDOWN                                             NtStatus = 0xC00002EB
	STATUS_DS_INIT_FAILURE_CONSOLE                                     NtStatus = 0xC00002EC
	STATUS_DS_SAM_INIT_FAILURE_CONSOLE                                 NtStatus = 0xC00002ED
	STATUS_UNFINISHED_CONTEXT_DELETED                                  NtStatus = 0xC00002EE
	STATUS_NO_TGT_REPLY                                                NtStatus = 0xC00002EF
	STATUS_OBJECTID_NOT_FOUND                                          NtStatus = 0xC00002F0
	STATUS_NO_IP_ADDRESSES                                             NtStatus = 0xC00002F1
	STATUS_WRONG_CREDENTIAL_HANDLE                                     NtStatus = 0xC00002F2
	STATUS_CRYPTO_SYSTEM_INVALID                                       NtStatus = 0xC00002F3
	STATUS_MAX_REFERRALS_EXCEEDED                                      NtStatus = 0xC00002F4
	STATUS_MUST_BE_KDC                                                 NtStatus = 0xC00002F5
	STATUS_STRONG_CRYPTO_NOT_SUPPORTED                                 NtStatus = 0xC00002F6
	STATUS_TOO_MANY_PRINCIPALS                                         NtStatus = 0xC00002F7
	STATUS_NO_PA_DATA                                                  NtStatus = 0xC00002F8
	STATUS_PKINIT_NAME_MISMATCH                                        NtStatus = 0xC00002F9
	STATUS_SMARTCARD_LOGON_REQUIRED                                    NtStatus = 0xC00002FA
	STATUS_KDC_INVALID_REQUEST                                         NtStatus = 0xC00002FB
	STATUS_KDC_UNABLE_TO_REFER                                         NtStatus = 0xC00002FC
	STATUS_KDC_UNKNOWN_ETYPE                                           NtStatus = 0xC00002FD
	STATUS_SHUTDOWN_IN_PROGRESS                                        NtStatus = 0xC00002FE
	STATUS_SERVER_SHUTDOWN_IN_PROGRESS                                 NtStatus = 0xC00002FF
	STATUS_NOT_SUPPORTED_ON_SBS                                        NtStatus = 0xC0000300
	STATUS_WMI_GUID_DISCONNECTED                                       NtStatus = 0xC0000301
	STATUS_WMI_ALREADY_DISABLED                                        NtStatus = 0xC0000302
	STATUS_WMI_ALREADY_ENABLED                                         NtStatus = 0xC0000303
	STATUS_MFT_TOO_FRAGMENTED                                          NtStatus = 0xC0000304
	STATUS_COPY_PROTECTION_FAILURE                                     NtStatus = 0xC0000305
	STATUS_CSS_AUTHENTICATION_FAILURE                                  NtStatus = 0xC0000306
	STATUS_CSS_KEY_NOT_PRESENT                                         NtStatus = 0xC0000307
	STATUS_CSS_KEY_NOT_ESTABLISHED                                     NtStatus = 0xC0000308
	STATUS_CSS_SCRAMBLED_SECTOR                                        NtStatus = 0xC0000309
	STATUS_CSS_REGION_MISMATCH                                         NtStatus = 0xC000030A
	STATUS_CSS_RESETS_EXHAUSTED                                        NtStatus = 0xC000030B
	STATUS_PKINIT_FAILURE                                              NtStatus = 0xC0000320
	STATUS_SMARTCARD_SUBSYSTEM_FAILURE                                 NtStatus = 0xC0000321
	STATUS_NO_KERB_KEY                                                 NtStatus = 0xC0000322
	STATUS_HOST_DOWN                                                   NtStatus = 0xC0000350
	STATUS_UNSUPPORTED_PREAUTH                                         NtStatus = 0xC0000351
	STATUS_EFS_ALG_BLOB_TOO_BIG                                        NtStatus = 0xC0000352
	STATUS_PORT_NOT_SET                                                NtStatus = 0xC0000353
	STATUS_DEBUGGER_INACTIVE                                           NtStatus = 0xC0000354
	STATUS_DS_VERSION_CHECK_FAILURE                                    NtStatus = 0xC0000355
	STATUS_AUDITING_DISABLED                                           NtStatus = 0xC0000356
	STATUS_PRENT4_MACHINE_ACCOUNT                                      NtStatus = 0xC0000357
	STATUS_DS_AG_CANT_HAVE_UNIVERSAL_MEMBER                            NtStatus = 0xC0000358
	STATUS_INVALID_IMAGE_WIN_32                                        NtStatus = 0xC0000359
	STATUS_INVALID_IMAGE_WIN_64                                        NtStatus = 0xC000035A
	STATUS_BAD_BINDINGS                                                NtStatus = 0xC000035B
	STATUS_NETWORK_SESSION_EXPIRED                                     NtStatus = 0xC000035C
	STATUS_APPHELP_BLOCK                                               NtStatus = 0xC000035D
	STATUS_ALL_SIDS_FILTERED                                           NtStatus = 0xC000035E
	STATUS_NOT_SAFE_MODE_DRIVER                                        NtStatus = 0xC000035F
	STATUS_ACCESS_DISABLED_BY_POLICY_DEFAULT                           NtStatus = 0xC0000361
	STATUS_ACCESS_DISABLED_BY_POLICY_PATH                              NtStatus = 0xC0000362
	STATUS_ACCESS_DISABLED_BY_POLICY_PUBLISHER                         NtStatus = 0xC0000363
	STATUS_ACCESS_DISABLED_BY_POLICY_OTHER                             NtStatus = 0xC0000364
	STATUS_FAILED_DRIVER_ENTRY                                         NtStatus = 0xC0000365
	STATUS_DEVICE_ENUMERATION_ERROR                                    NtStatus = 0xC0000366
	STATUS_MOUNT_POINT_NOT_RESOLVED                                    NtStatus = 0xC0000368
	STATUS_INVALID_DEVICE_OBJECT_PARAMETER                             NtStatus = 0xC0000369
	STATUS_MCA_OCCURED                                                 NtStatus = 0xC000036A
	STATUS_DRIVER_BLOCKED_CRITICAL                                     NtStatus = 0xC000036B
	STATUS_DRIVER_BLOCKED                                              NtStatus = 0xC000036C
	STATUS_DRIVER_DATABASE_ERROR                                       NtStatus = 0xC000036D
	STATUS_SYSTEM_HIVE_TOO_LARGE                                       NtStatus = 0xC000036E
	STATUS_INVALID_IMPORT_OF_NON_DLL                                   NtStatus = 0xC000036F
	STATUS_NO_SECRETS                                                  NtStatus = 0xC0000371
	STATUS_ACCESS_DISABLED_NO_SAFER_UI_BY_POLICY                       NtStatus = 0xC0000372
	STATUS_FAILED_STACK_SWITCH                                         NtStatus = 0xC0000373
	STATUS_HEAP_CORRUPTION                                             NtStatus = 0xC0000374
	STATUS_SMARTCARD_WRONG_PIN                                         NtStatus = 0xC0000380
	STATUS_SMARTCARD_CARD_BLOCKED                                      NtStatus = 0xC0000381
	STATUS_SMARTCARD_CARD_NOT_AUTHENTICATED                            NtStatus = 0xC0000382
	STATUS_SMARTCARD_NO_CARD                                           NtStatus = 0xC0000383
	STATUS_SMARTCARD_NO_KEY_CONTAINER                                  NtStatus = 0xC0000384
	STATUS_SMARTCARD_NO_CERTIFICATE                                    NtStatus = 0xC0000385
	STATUS_SMARTCARD_NO_KEYSET                                         NtStatus = 0xC0000386
	STATUS_SMARTCARD_IO_ERROR                                          NtStatus = 0xC0000387
	STATUS_DOWNGRADE_DETECTED                                          NtStatus = 0xC0000388
	STATUS_SMARTCARD_CERT_REVOKED                                      NtStatus = 0xC0000389
	STATUS_ISSUING_CA_UNTRUSTED                                        NtStatus = 0xC000038A
	STATUS_REVOCATION_OFFLINE_C                                        NtStatus = 0xC000038B
	STATUS_PKINIT_CLIENT_FAILURE                                       NtStatus = 0xC000038C
	STATUS_SMARTCARD_CERT_EXPIRED                                      NtStatus = 0xC000038D
	STATUS_DRIVER_FAILED_PRIOR_UNLOAD                                  NtStatus = 0xC000038E
	STATUS_SMARTCARD_SILENT_CONTEXT                                    NtStatus = 0xC000038F
	STATUS_PER_USER_TRUST_QUOTA_EXCEEDED                               NtStatus = 0xC0000401
	STATUS_ALL_USER_TRUST_QUOTA_EXCEEDED                               NtStatus = 0xC0000402
	STATUS_USER_DELETE_TRUST_QUOTA_EXCEEDED                            NtStatus = 0xC0000403
	STATUS_DS_NAME_NOT_UNIQUE                                          NtStatus = 0xC0000404
	STATUS_DS_DUPLICATE_ID_FOUND                                       NtStatus = 0xC0000405
	STATUS_DS_GROUP_CONVERSION_ERROR                                   NtStatus = 0xC0000406
	STATUS_VOLSNAP_PREPARE_HIBERNATE                                   NtStatus = 0xC0000407
	STATUS_USER2USER_REQUIRED                                          NtStatus = 0xC0000408
	STATUS_STACK_BUFFER_OVERRUN                                        NtStatus = 0xC0000409
	STATUS_NO_S4U_PROT_SUPPORT                                         NtStatus = 0xC000040A
	STATUS_CROSSREALM_DELEGATION_FAILURE                               NtStatus = 0xC000040B
	STATUS_REVOCATION_OFFLINE_KDC                                      NtStatus = 0xC000040C
	STATUS_ISSUING_CA_UNTRUSTED_KDC                                    NtStatus = 0xC000040D
	STATUS_KDC_CERT_EXPIRED                                            NtStatus = 0xC000040E
	STATUS_KDC_CERT_REVOKED                                            NtStatus = 0xC000040F
	STATUS_PARAMETER_QUOTA_EXCEEDED                                    NtStatus = 0xC0000410
	STATUS_HIBERNATION_FAILURE                                         NtStatus = 0xC0000411
	STATUS_DELAY_LOAD_FAILED                                           NtStatus = 0xC0000412
	STATUS_AUTHENTICATION_FIREWALL_FAILED                              NtStatus = 0xC0000413
	STATUS_VDM_DISALLOWED                                              NtStatus = 0xC0000414
	STATUS_HUNG_DISPLAY_DRIVER_THREAD                                  NtStatus = 0xC0000415
	STATUS_INSUFFICIENT_RESOURCE_FOR_SPECIFIED_SHARED_SECTION_SIZE     NtStatus = 0xC0000416
	STATUS_INVALID_CRUNTIME_PARAMETER                                  NtStatus = 0xC0000417
	STATUS_NTLM_BLOCKED                                                NtStatus = 0xC0000418
	STATUS_DS_SRC_SID_EXISTS_IN_FOREST                                 NtStatus = 0xC0000419
	STATUS_DS_DOMAIN_NAME_EXISTS_IN_FOREST                             NtStatus = 0xC000041A
	STATUS_DS_FLAT_NAME_EXISTS_IN_FOREST                               NtStatus = 0xC000041B
	STATUS_INVALID_USER_PRINCIPAL_NAME                                 NtStatus = 0xC000041C
	STATUS_ASSERTION_FAILURE                                           NtStatus = 0xC0000420
	STATUS_VERIFIER_STOP                                               NtStatus = 0xC0000421
	STATUS_CALLBACK_POP_STACK                                          NtStatus = 0xC0000423
	STATUS_INCOMPATIBLE_DRIVER_BLOCKED                                 NtStatus = 0xC0000424
	STATUS_HIVE_UNLOADED                                               NtStatus = 0xC0000425
	STATUS_COMPRESSION_DISABLED                                        NtStatus = 0xC0000426
	STATUS_FILE_SYSTEM_LIMITATION                                      NtStatus = 0xC0000427
	STATUS_INVALID_IMAGE_HASH                                          NtStatus = 0xC0000428
	STATUS_NOT_CAPABLE                                                 NtStatus = 0xC0000429
	STATUS_REQUEST_OUT_OF_SEQUENCE                                     NtStatus = 0xC000042A
	STATUS_IMPLEMENTATION_LIMIT                                        NtStatus = 0xC000042B
	STATUS_ELEVATION_REQUIRED                                          NtStatus = 0xC000042C
	STATUS_NO_SECURITY_CONTEXT                                         NtStatus = 0xC000042D
	STATUS_PKU2U_CERT_FAILURE                                          NtStatus = 0xC000042E
	STATUS_BEYOND_VDL                                                  NtStatus = 0xC0000432
	STATUS_ENCOUNTERED_WRITE_IN_PROGRESS                               NtStatus = 0xC0000433
	STATUS_PTE_CHANGED                                                 NtStatus = 0xC0000434
	STATUS_PURGE_FAILED                                                NtStatus = 0xC0000435
	STATUS_CRED_REQUIRES_CONFIRMATION                                  NtStatus = 0xC0000440
	STATUS_CS_ENCRYPTION_INVALID_SERVER_RESPONSE                       NtStatus = 0xC0000441
	STATUS_CS_ENCRYPTION_UNSUPPORTED_SERVER                            NtStatus = 0xC0000442
	STATUS_CS_ENCRYPTION_EXISTING_ENCRYPTED_FILE                       NtStatus = 0xC0000443
	STATUS_CS_ENCRYPTION_NEW_ENCRYPTED_FILE                            NtStatus = 0xC0000444
	STATUS_CS_ENCRYPTION_FILE_NOT_CSE                                  NtStatus = 0xC0000445
	STATUS_INVALID_LABEL                                               NtStatus = 0xC0000446
	STATUS_DRIVER_PROCESS_TERMINATED                                   NtStatus = 0xC0000450
	STATUS_AMBIGUOUS_SYSTEM_DEVICE                                     NtStatus = 0xC0000451
	STATUS_SYSTEM_DEVICE_NOT_FOUND                                     NtStatus = 0xC0000452
	STATUS_RESTART_BOOT_APPLICATION                                    NtStatus = 0xC0000453
	STATUS_INSUFFICIENT_NVRAM_RESOURCES                                NtStatus = 0xC0000454
	STATUS_NO_RANGES_PROCESSED                                         NtStatus = 0xC0000460
	STATUS_DEVICE_FEATURE_NOT_SUPPORTED                                NtStatus = 0xC0000463
	STATUS_DEVICE_UNREACHABLE                                          NtStatus = 0xC0000464
	STATUS_INVALID_TOKEN                                               NtStatus = 0xC0000465
	STATUS_SERVER_UNAVAILABLE                                          NtStatus = 0xC0000466
	STATUS_INVALID_TASK_NAME                                           NtStatus = 0xC0000500
	STATUS_INVALID_TASK_INDEX                                          NtStatus = 0xC0000501
	STATUS_THREAD_ALREADY_IN_TASK                                      NtStatus = 0xC0000502
	STATUS_CALLBACK_BYPASS                                             NtStatus = 0xC0000503
	STATUS_FAIL_FAST_EXCEPTION                                         NtStatus = 0xC0000602
	STATUS_IMAGE_CERT_REVOKED                                          NtStatus = 0xC0000603
	STATUS_PORT_CLOSED                                                 NtStatus = 0xC0000700
	STATUS_MESSAGE_LOST                                                NtStatus = 0xC0000701
	STATUS_INVALID_MESSAGE                                             NtStatus = 0xC0000702
	STATUS_REQUEST_CANCELED                                            NtStatus = 0xC0000703
	STATUS_RECURSIVE_DISPATCH                                          NtStatus = 0xC0000704
	STATUS_LPC_RECEIVE_BUFFER_EXPECTED                                 NtStatus = 0xC0000705
	STATUS_LPC_INVALID_CONNECTION_USAGE                                NtStatus = 0xC0000706
	STATUS_LPC_REQUESTS_NOT_ALLOWED                                    NtStatus = 0xC0000707
	STATUS_RESOURCE_IN_USE                                             NtStatus = 0xC0000708
	STATUS_HARDWARE_MEMORY_ERROR                                       NtStatus = 0xC0000709
	STATUS_THREADPOOL_HANDLE_EXCEPTION                                 NtStatus = 0xC000070A
	STATUS_THREADPOOL_SET_EVENT_ON_COMPLETION_FAILED                   NtStatus = 0xC000070B
	STATUS_THREADPOOL_RELEASE_SEMAPHORE_ON_COMPLETION_FAILED           NtStatus = 0xC000070C
	STATUS_THREADPOOL_RELEASE_MUTEX_ON_COMPLETION_FAILED               NtStatus = 0xC000070D
	STATUS_THREADPOOL_FREE_LIBRARY_ON_COMPLETION_FAILED                NtStatus = 0xC000070E
	STATUS_THREADPOOL_RELEASED_DURING_OPERATION                        NtStatus = 0xC000070F
	STATUS_CALLBACK_RETURNED_WHILE_IMPERSONATING                       NtStatus = 0xC0000710
	STATUS_APC_RETURNED_WHILE_IMPERSONATING                            NtStatus = 0xC0000711
	STATUS_PROCESS_IS_PROTECTED                                        NtStatus = 0xC0000712
	STATUS_MCA_EXCEPTION                                               NtStatus = 0xC0000713
	STATUS_CERTIFICATE_MAPPING_NOT_UNIQUE                              NtStatus = 0xC0000714
	STATUS_SYMLINK_CLASS_DISABLED                                      NtStatus = 0xC0000715
	STATUS_INVALID_IDN_NORMALIZATION                                   NtStatus = 0xC0000716
	STATUS_NO_UNICODE_TRANSLATION                                      NtStatus = 0xC0000717
	STATUS_ALREADY_REGISTERED                                          NtStatus = 0xC0000718
	STATUS_CONTEXT_MISMATCH                                            NtStatus = 0xC0000719
	STATUS_PORT_ALREADY_HAS_COMPLETION_LIST                            NtStatus = 0xC000071A
	STATUS_CALLBACK_RETURNED_THREAD_PRIORITY                           NtStatus = 0xC000071B
	STATUS_INVALID_THREAD                                              NtStatus = 0xC000071C
	STATUS_CALLBACK_RETURNED_TRANSACTION                               NtStatus = 0xC000071D
	STATUS_CALLBACK_RETURNED_LDR_LOCK                                  NtStatus = 0xC000071E
	STATUS_CALLBACK_RETURNED_LANG                                      NtStatus = 0xC000071F
	STATUS_CALLBACK_RETURNED_PRI_BACK                                  NtStatus = 0xC0000720
	STATUS_DISK_REPAIR_DISABLED                                        NtStatus = 0xC0000800
	STATUS_DS_DOMAIN_RENAME_IN_PROGRESS                                NtStatus = 0xC0000801
	STATUS_DISK_QUOTA_EXCEEDED                                         NtStatus = 0xC0000802
	STATUS_CONTENT_BLOCKED                                             NtStatus = 0xC0000804
	STATUS_BAD_CLUSTERS                                                NtStatus = 0xC0000805
	STATUS_VOLUME_DIRTY                                                NtStatus = 0xC0000806
	STATUS_FILE_CHECKED_OUT                                            NtStatus = 0xC0000901
	STATUS_CHECKOUT_REQUIRED                                           NtStatus = 0xC0000902
	STATUS_BAD_FILE_TYPE                                               NtStatus = 0xC0000903
	STATUS_FILE_TOO_LARGE                                              NtStatus = 0xC0000904
	STATUS_FORMS_AUTH_REQUIRED                                         NtStatus = 0xC0000905
	STATUS_VIRUS_INFECTED                                              NtStatus = 0xC0000906
	STATUS_VIRUS_DELETED                                               NtStatus = 0xC0000907
	STATUS_BAD_MCFG_TABLE                                              NtStatus = 0xC0000908
	STATUS_CANNOT_BREAK_OPLOCK                                         NtStatus = 0xC0000909
	STATUS_WOW_ASSERTION                                               NtStatus = 0xC0009898
	STATUS_INVALID_SIGNATURE                                           NtStatus = 0xC000A000
	STATUS_HMAC_NOT_SUPPORTED                                          NtStatus = 0xC000A001
	STATUS_IPSEC_QUEUE_OVERFLOW                                        NtStatus = 0xC000A010
	STATUS_ND_QUEUE_OVERFLOW                                           NtStatus = 0xC000A011
	STATUS_HOPLIMIT_EXCEEDED                                           NtStatus = 0xC000A012
	STATUS_PROTOCOL_NOT_SUPPORTED                                      NtStatus = 0xC000A013
	STATUS_LOST_WRITEBEHIND_DATA_NETWORK_DISCONNECTED                  NtStatus = 0xC000A080
	STATUS_LOST_WRITEBEHIND_DATA_NETWORK_SERVER_ERROR                  NtStatus = 0xC000A081
	STATUS_LOST_WRITEBEHIND_DATA_LOCAL_DISK_ERROR                      NtStatus = 0xC000A082
	STATUS_XML_PARSE_ERROR                                             NtStatus = 0xC000A083
	STATUS_XMLDSIG_ERROR                                               NtStatus = 0xC000A084
	STATUS_WRONG_COMPARTMENT                                           NtStatus = 0xC000A085
	STATUS_AUTHIP_FAILURE                                              NtStatus = 0xC000A086
	STATUS_DS_OID_MAPPED_GROUP_CANT_HAVE_MEMBERS                       NtStatus = 0xC000A087
	STATUS_DS_OID_NOT_FOUND                                            NtStatus = 0xC000A088
	STATUS_HASH_NOT_SUPPORTED                                          NtStatus = 0xC000A100
	STATUS_HASH_NOT_PRESENT                                            NtStatus = 0xC000A101
	STATUS_OFFLOAD_READ_FLT_NOT_SUPPORTED                              NtStatus = 0xC000A2A1
	STATUS_OFFLOAD_WRITE_FLT_NOT_SUPPORTED                             NtStatus = 0xC000A2A2
	STATUS_OFFLOAD_READ_FILE_NOT_SUPPORTED                             NtStatus = 0xC000A2A3
	STATUS_OFFLOAD_WRITE_FILE_NOT_SUPPORTED                            NtStatus = 0xC000A2A4
	DBG_NO_STATE_CHANGE                                                NtStatus = 0xC0010001
	DBG_APP_NOT_IDLE                                                   NtStatus = 0xC0010002
	RPC_NT_INVALID_STRING_BINDING                                      NtStatus = 0xC0020001
	RPC_NT_WRONG_KIND_OF_BINDING                                       NtStatus = 0xC0020002
	RPC_NT_INVALID_BINDING                                             NtStatus = 0xC0020003
	RPC_NT_PROTSEQ_NOT_SUPPORTED                                       NtStatus = 0xC0020004
	RPC_NT_INVALID_RPC_PROTSEQ                                         NtStatus = 0xC0020005
	RPC_NT_INVALID_STRING_UUID                                         NtStatus = 0xC0020006
	RPC_NT_INVALID_ENDPOINT_FORMAT                                     NtStatus = 0xC0020007
	RPC_NT_INVALID_NET_ADDR                                            NtStatus = 0xC0020008
	RPC_NT_NO_ENDPOINT_FOUND                                           NtStatus = 0xC0020009
	RPC_NT_INVALID_TIMEOUT                                             NtStatus = 0xC002000A
	RPC_NT_OBJECT_NOT_FOUND                                            NtStatus = 0xC002000B
	RPC_NT_ALREADY_REGISTERED                                          NtStatus = 0xC002000C
	RPC_NT_TYPE_ALREADY_REGISTERED                                     NtStatus = 0xC002000D
	RPC_NT_ALREADY_LISTENING                                           NtStatus = 0xC002000E
	RPC_NT_NO_PROTSEQS_REGISTERED                                      NtStatus = 0xC002000F
	RPC_NT_NOT_LISTENING                                               NtStatus = 0xC0020010
	RPC_NT_UNKNOWN_MGR_TYPE                                            NtStatus = 0xC0020011
	RPC_NT_UNKNOWN_IF                                                  NtStatus = 0xC0020012
	RPC_NT_NO_BINDINGS                                                 NtStatus = 0xC0020013
	RPC_NT_NO_PROTSEQS                                                 NtStatus = 0xC0020014
	RPC_NT_CANT_CREATE_ENDPOINT                                        NtStatus = 0xC0020015
	RPC_NT_OUT_OF_RESOURCES                                            NtStatus = 0xC0020016
	RPC_NT_SERVER_UNAVAILABLE                                          NtStatus = 0xC0020017
	RPC_NT_SERVER_TOO_BUSY                                             NtStatus = 0xC0020018
	RPC_NT_INVALID_NETWORK_OPTIONS                                     NtStatus = 0xC0020019
	RPC_NT_NO_CALL_ACTIVE                                              NtStatus = 0xC002001A
	RPC_NT_CALL_FAILED                                                 NtStatus = 0xC002001B
	RPC_NT_CALL_FAILED_DNE                                             NtStatus = 0xC002001C
	RPC_NT_PROTOCOL_ERROR                                              NtStatus = 0xC002001D
	RPC_NT_UNSUPPORTED_TRANS_SYN                                       NtStatus = 0xC002001F
	RPC_NT_UNSUPPORTED_TYPE                                            NtStatus = 0xC0020021
	RPC_NT_INVALID_TAG                                                 NtStatus = 0xC0020022
	RPC_NT_INVALID_BOUND                                               NtStatus = 0xC0020023
	RPC_NT_NO_ENTRY_NAME                                               NtStatus = 0xC0020024
	RPC_NT_INVALID_NAME_SYNTAX                                         NtStatus = 0xC0020025
	RPC_NT_UNSUPPORTED_NAME_SYNTAX                                     NtStatus = 0xC0020026
	RPC_NT_UUID_NO_ADDRESS                                             NtStatus = 0xC0020028
	RPC_NT_DUPLICATE_ENDPOINT                                          NtStatus = 0xC0020029
	RPC_NT_UNKNOWN_AUTHN_TYPE                                          NtStatus = 0xC002002A
	RPC_NT_MAX_CALLS_TOO_SMALL                                         NtStatus = 0xC002002B
	RPC_NT_STRING_TOO_LONG                                             NtStatus = 0xC002002C
	RPC_NT_PROTSEQ_NOT_FOUND                                           NtStatus = 0xC002002D
	RPC_NT_PROCNUM_OUT_OF_RANGE                                        NtStatus = 0xC002002E
	RPC_NT_BINDING_HAS_NO_AUTH                                         NtStatus = 0xC002002F
	RPC_NT_UNKNOWN_AUTHN_SERVICE                                       NtStatus = 0xC0020030
	RPC_NT_UNKNOWN_AUTHN_LEVEL                                         NtStatus = 0xC0020031
	RPC_NT_INVALID_AUTH_IDENTITY                                       NtStatus = 0xC0020032
	RPC_NT_UNKNOWN_AUTHZ_SERVICE                                       NtStatus = 0xC0020033
	EPT_NT_INVALID_ENTRY                                               NtStatus = 0xC0020034
	EPT_NT_CANT_PERFORM_OP                                             NtStatus = 0xC0020035
	EPT_NT_NOT_REGISTERED                                              NtStatus = 0xC0020036
	RPC_NT_NOTHING_TO_EXPORT                                           NtStatus = 0xC0020037
	RPC_NT_INCOMPLETE_NAME                                             NtStatus = 0xC0020038
	RPC_NT_INVALID_VERS_OPTION                                         NtStatus = 0xC0020039
	RPC_NT_NO_MORE_MEMBERS                                             NtStatus = 0xC002003A
	RPC_NT_NOT_ALL_OBJS_UNEXPORTED                                     NtStatus = 0xC002003B
	RPC_NT_INTERFACE_NOT_FOUND                                         NtStatus = 0xC002003C
	RPC_NT_ENTRY_ALREADY_EXISTS                                        NtStatus = 0xC002003D
	RPC_NT_ENTRY_NOT_FOUND                                             NtStatus = 0xC002003E
	RPC_NT_NAME_SERVICE_UNAVAILABLE                                    NtStatus = 0xC002003F
	RPC_NT_INVALID_NAF_ID                                              NtStatus = 0xC0020040
	RPC_NT_CANNOT_SUPPORT                                              NtStatus = 0xC0020041
	RPC_NT_NO_CONTEXT_AVAILABLE                                        NtStatus = 0xC0020042
	RPC_NT_INTERNAL_ERROR                                              NtStatus = 0xC0020043
	RPC_NT_ZERO_DIVIDE                                                 NtStatus = 0xC0020044
	RPC_NT_ADDRESS_ERROR                                               NtStatus = 0xC0020045
	RPC_NT_FP_DIV_ZERO                                                 NtStatus = 0xC0020046
	RPC_NT_FP_UNDERFLOW                                                NtStatus = 0xC0020047
	RPC_NT_FP_OVERFLOW                                                 NtStatus = 0xC0020048
	RPC_NT_CALL_IN_PROGRESS                                            NtStatus = 0xC0020049
	RPC_NT_NO_MORE_BINDINGS                                            NtStatus = 0xC002004A
	RPC_NT_GROUP_MEMBER_NOT_FOUND                                      NtStatus = 0xC002004B
	EPT_NT_CANT_CREATE                                                 NtStatus = 0xC002004C
	RPC_NT_INVALID_OBJECT                                              NtStatus = 0xC002004D
	RPC_NT_NO_INTERFACES                                               NtStatus = 0xC002004F
	RPC_NT_CALL_CANCELLED                                              NtStatus = 0xC0020050
	RPC_NT_BINDING_INCOMPLETE                                          NtStatus = 0xC0020051
	RPC_NT_COMM_FAILURE                                                NtStatus = 0xC0020052
	RPC_NT_UNSUPPORTED_AUTHN_LEVEL                                     NtStatus = 0xC0020053
	RPC_NT_NO_PRINC_NAME                                               NtStatus = 0xC0020054
	RPC_NT_NOT_RPC_ERROR                                               NtStatus = 0xC0020055
	RPC_NT_SEC_PKG_ERROR                                               NtStatus = 0xC0020057
	RPC_NT_NOT_CANCELLED                                               NtStatus = 0xC0020058
	RPC_NT_INVALID_ASYNC_HANDLE                                        NtStatus = 0xC0020062
	RPC_NT_INVALID_ASYNC_CALL                                          NtStatus = 0xC0020063
	RPC_NT_PROXY_ACCESS_DENIED                                         NtStatus = 0xC0020064
	RPC_NT_NO_MORE_ENTRIES                                             NtStatus = 0xC0030001
	RPC_NT_SS_CHAR_TRANS_OPEN_FAIL                                     NtStatus = 0xC0030002
	RPC_NT_SS_CHAR_TRANS_SHORT_FILE                                    NtStatus = 0xC0030003
	RPC_NT_SS_IN_NULL_CONTEXT                                          NtStatus = 0xC0030004
	RPC_NT_SS_CONTEXT_MISMATCH                                         NtStatus = 0xC0030005
	RPC_NT_SS_CONTEXT_DAMAGED                                          NtStatus = 0xC0030006
	RPC_NT_SS_HANDLES_MISMATCH                                         NtStatus = 0xC0030007
	RPC_NT_SS_CANNOT_GET_CALL_HANDLE                                   NtStatus = 0xC0030008
	RPC_NT_NULL_REF_POINTER                                            NtStatus = 0xC0030009
	RPC_NT_ENUM_VALUE_OUT_OF_RANGE                                     NtStatus = 0xC003000A
	RPC_NT_BYTE_COUNT_TOO_SMALL                                        NtStatus = 0xC003000B
	RPC_NT_BAD_STUB_DATA                                               NtStatus = 0xC003000C
	RPC_NT_INVALID_ES_ACTION                                           NtStatus = 0xC0030059
	RPC_NT_WRONG_ES_VERSION                                            NtStatus = 0xC003005A
	RPC_NT_WRONG_STUB_VERSION                                          NtStatus = 0xC003005B
	RPC_NT_INVALID_PIPE_OBJECT                                         NtStatus = 0xC003005C
	RPC_NT_INVALID_PIPE_OPERATION                                      NtStatus = 0xC003005D
	RPC_NT_WRONG_PIPE_VERSION                                          NtStatus = 0xC003005E
	RPC_NT_PIPE_CLOSED                                                 NtStatus = 0xC003005F
	RPC_NT_PIPE_DISCIPLINE_ERROR                                       NtStatus = 0xC0030060
	RPC_NT_PIPE_EMPTY                                                  NtStatus = 0xC0030061
	STATUS_PNP_BAD_MPS_TABLE                                           NtStatus = 0xC0040035
	STATUS_PNP_TRANSLATION_FAILED                                      NtStatus = 0xC0040036
	STATUS_PNP_IRQ_TRANSLATION_FAILED                                  NtStatus = 0xC0040037
	STATUS_PNP_INVALID_ID                                              NtStatus = 0xC0040038
	STATUS_IO_REISSUE_AS_CACHED                                        NtStatus = 0xC0040039
	STATUS_CTX_WINSTATION_NAME_INVALID                                 NtStatus = 0xC00A0001
	STATUS_CTX_INVALID_PD                                              NtStatus = 0xC00A0002
	STATUS_CTX_PD_NOT_FOUND                                            NtStatus = 0xC00A0003
	STATUS_CTX_CLOSE_PENDING                                           NtStatus = 0xC00A0006
	STATUS_CTX_NO_OUTBUF                                               NtStatus = 0xC00A0007
	STATUS_CTX_MODEM_INF_NOT_FOUND                                     NtStatus = 0xC00A0008
	STATUS_CTX_INVALID_MODEMNAME                                       NtStatus = 0xC00A0009
	STATUS_CTX_RESPONSE_ERROR                                          NtStatus = 0xC00A000A
	STATUS_CTX_MODEM_RESPONSE_TIMEOUT                                  NtStatus = 0xC00A000B
	STATUS_CTX_MODEM_RESPONSE_NO_CARRIER                               NtStatus = 0xC00A000C
	STATUS_CTX_MODEM_RESPONSE_NO_DIALTONE                              NtStatus = 0xC00A000D
	STATUS_CTX_MODEM_RESPONSE_BUSY                                     NtStatus = 0xC00A000E
	STATUS_CTX_MODEM_RESPONSE_VOICE                                    NtStatus = 0xC00A000F
	STATUS_CTX_TD_ERROR                                                NtStatus = 0xC00A0010
	STATUS_CTX_LICENSE_CLIENT_INVALID                                  NtStatus = 0xC00A0012
	STATUS_CTX_LICENSE_NOT_AVAILABLE                                   NtStatus = 0xC00A0013
	STATUS_CTX_LICENSE_EXPIRED                                         NtStatus = 0xC00A0014
	STATUS_CTX_WINSTATION_NOT_FOUND                                    NtStatus = 0xC00A0015
	STATUS_CTX_WINSTATION_NAME_COLLISION                               NtStatus = 0xC00A0016
	STATUS_CTX_WINSTATION_BUSY                                         NtStatus = 0xC00A0017
	STATUS_CTX_BAD_VIDEO_MODE                                          NtStatus = 0xC00A0018
	STATUS_CTX_GRAPHICS_INVALID                                        NtStatus = 0xC00A0022
	STATUS_CTX_NOT_CONSOLE                                             NtStatus = 0xC00A0024
	STATUS_CTX_CLIENT_QUERY_TIMEOUT                                    NtStatus = 0xC00A0026
	STATUS_CTX_CONSOLE_DISCONNECT                                      NtStatus = 0xC00A0027
	STATUS_CTX_CONSOLE_CONNECT                                         NtStatus = 0xC00A0028
	STATUS_CTX_SHADOW_DENIED                                           NtStatus = 0xC00A002A
	STATUS_CTX_WINSTATION_ACCESS_DENIED                                NtStatus = 0xC00A002B
	STATUS_CTX_INVALID_WD                                              NtStatus = 0xC00A002E
	STATUS_CTX_WD_NOT_FOUND                                            NtStatus = 0xC00A002F
	STATUS_CTX_SHADOW_INVALID                                          NtStatus = 0xC00A0030
	STATUS_CTX_SHADOW_DISABLED                                         NtStatus = 0xC00A0031
	STATUS_RDP_PROTOCOL_ERROR                                          NtStatus = 0xC00A0032
	STATUS_CTX_CLIENT_LICENSE_NOT_SET                                  NtStatus = 0xC00A0033
	STATUS_CTX_CLIENT_LICENSE_IN_USE                                   NtStatus = 0xC00A0034
	STATUS_CTX_SHADOW_ENDED_BY_MODE_CHANGE                             NtStatus = 0xC00A0035
	STATUS_CTX_SHADOW_NOT_RUNNING                                      NtStatus = 0xC00A0036
	STATUS_CTX_LOGON_DISABLED                                          NtStatus = 0xC00A0037
	STATUS_CTX_SECURITY_LAYER_ERROR                                    NtStatus = 0xC00A0038
	STATUS_TS_INCOMPATIBLE_SESSIONS                                    NtStatus = 0xC00A0039
	STATUS_MUI_FILE_NOT_FOUND                                          NtStatus = 0xC00B0001
	STATUS_MUI_INVALID_FILE                                            NtStatus = 0xC00B0002
	STATUS_MUI_INVALID_RC_CONFIG                                       NtStatus = 0xC00B0003
	STATUS_MUI_INVALID_LOCALE_NAME                                     NtStatus = 0xC00B0004
	STATUS_MUI_INVALID_ULTIMATEFALLBACK_NAME                           NtStatus = 0xC00B0005
	STATUS_MUI_FILE_NOT_LOADED                                         NtStatus = 0xC00B0006
	STATUS_RESOURCE_ENUM_USER_STOP                                     NtStatus = 0xC00B0007
	STATUS_CLUSTER_INVALID_NODE                                        NtStatus = 0xC0130001
	STATUS_CLUSTER_NODE_EXISTS                                         NtStatus = 0xC0130002
	STATUS_CLUSTER_JOIN_IN_PROGRESS                                    NtStatus = 0xC0130003
	STATUS_CLUSTER_NODE_NOT_FOUND                                      NtStatus = 0xC0130004
	STATUS_CLUSTER_LOCAL_NODE_NOT_FOUND                                NtStatus = 0xC0130005
	STATUS_CLUSTER_NETWORK_EXISTS                                      NtStatus = 0xC0130006
	STATUS_CLUSTER_NETWORK_NOT_FOUND                                   NtStatus = 0xC0130007
	STATUS_CLUSTER_NETINTERFACE_EXISTS                                 NtStatus = 0xC0130008
	STATUS_CLUSTER_NETINTERFACE_NOT_FOUND                              NtStatus = 0xC0130009
	STATUS_CLUSTER_INVALID_REQUEST                                     NtStatus = 0xC013000A
	STATUS_CLUSTER_INVALID_NETWORK_PROVIDER                            NtStatus = 0xC013000B
	STATUS_CLUSTER_NODE_DOWN                                           NtStatus = 0xC013000C
	STATUS_CLUSTER_NODE_UNREACHABLE                                    NtStatus = 0xC013000D
	STATUS_CLUSTER_NODE_NOT_MEMBER                                     NtStatus = 0xC013000E
	STATUS_CLUSTER_JOIN_NOT_IN_PROGRESS                                NtStatus = 0xC013000F
	STATUS_CLUSTER_INVALID_NETWORK                                     NtStatus = 0xC0130010
	STATUS_CLUSTER_NO_NET_ADAPTERS                                     NtStatus = 0xC0130011
	STATUS_CLUSTER_NODE_UP                                             NtStatus = 0xC0130012
	STATUS_CLUSTER_NODE_PAUSED                                         NtStatus = 0xC0130013
	STATUS_CLUSTER_NODE_NOT_PAUSED                                     NtStatus = 0xC0130014
	STATUS_CLUSTER_NO_SECURITY_CONTEXT                                 NtStatus = 0xC0130015
	STATUS_CLUSTER_NETWORK_NOT_INTERNAL                                NtStatus = 0xC0130016
	STATUS_CLUSTER_POISONED                                            NtStatus = 0xC0130017
	STATUS_ACPI_INVALID_OPCODE                                         NtStatus = 0xC0140001
	STATUS_ACPI_STACK_OVERFLOW                                         NtStatus = 0xC0140002
	STATUS_ACPI_ASSERT_FAILED                                          NtStatus = 0xC0140003
	STATUS_ACPI_INVALID_INDEX                                          NtStatus = 0xC0140004
	STATUS_ACPI_INVALID_ARGUMENT                                       NtStatus = 0xC0140005
	STATUS_ACPI_FATAL                                                  NtStatus = 0xC0140006
	STATUS_ACPI_INVALID_SUPERNAME                                      NtStatus = 0xC0140007
	STATUS_ACPI_INVALID_ARGTYPE                                        NtStatus = 0xC0140008
	STATUS_ACPI_INVALID_OBJTYPE                                        NtStatus = 0xC0140009
	STATUS_ACPI_INVALID_TARGETTYPE                                     NtStatus = 0xC014000A
	STATUS_ACPI_INCORRECT_ARGUMENT_COUNT                               NtStatus = 0xC014000B
	STATUS_ACPI_ADDRESS_NOT_MAPPED                                     NtStatus = 0xC014000C
	STATUS_ACPI_INVALID_EVENTTYPE                                      NtStatus = 0xC014000D
	STATUS_ACPI_HANDLER_COLLISION                                      NtStatus = 0xC014000E
	STATUS_ACPI_INVALID_DATA                                           NtStatus = 0xC014000F
	STATUS_ACPI_INVALID_REGION                                         NtStatus = 0xC0140010
	STATUS_ACPI_INVALID_ACCESS_SIZE                                    NtStatus = 0xC0140011
	STATUS_ACPI_ACQUIRE_GLOBAL_LOCK                                    NtStatus = 0xC0140012
	STATUS_ACPI_ALREADY_INITIALIZED                                    NtStatus = 0xC0140013
	STATUS_ACPI_NOT_INITIALIZED                                        NtStatus = 0xC0140014
	STATUS_ACPI_INVALID_MUTEX_LEVEL                                    NtStatus = 0xC0140015
	STATUS_ACPI_MUTEX_NOT_OWNED                                        NtStatus = 0xC0140016
	STATUS_ACPI_MUTEX_NOT_OWNER                                        NtStatus = 0xC0140017
	STATUS_ACPI_RS_ACCESS                                              NtStatus = 0xC0140018
	STATUS_ACPI_INVALID_TABLE                                          NtStatus = 0xC0140019
	STATUS_ACPI_REG_HANDLER_FAILED                                     NtStatus = 0xC0140020
	STATUS_ACPI_POWER_REQUEST_FAILED                                   NtStatus = 0xC0140021
	STATUS_SXS_SECTION_NOT_FOUND                                       NtStatus = 0xC0150001
	STATUS_SXS_CANT_GEN_ACTCTX                                         NtStatus = 0xC0150002
	STATUS_SXS_INVALID_ACTCTXDATA_FORMAT                               NtStatus = 0xC0150003
	STATUS_SXS_ASSEMBLY_NOT_FOUND                                      NtStatus = 0xC0150004
	STATUS_SXS_MANIFEST_FORMAT_ERROR                                   NtStatus = 0xC0150005
	STATUS_SXS_MANIFEST_PARSE_ERROR                                    NtStatus = 0xC0150006
	STATUS_SXS_ACTIVATION_CONTEXT_DISABLED                             NtStatus = 0xC0150007
	STATUS_SXS_KEY_NOT_FOUND                                           NtStatus = 0xC0150008
	STATUS_SXS_VERSION_CONFLICT                                        NtStatus = 0xC0150009
	STATUS_SXS_WRONG_SECTION_TYPE                                      NtStatus = 0xC015000A
	STATUS_SXS_THREAD_QUERIES_DISABLED                                 NtStatus = 0xC015000B
	STATUS_SXS_ASSEMBLY_MISSING                                        NtStatus = 0xC015000C
	STATUS_SXS_PROCESS_DEFAULT_ALREADY_SET                             NtStatus = 0xC015000E
	STATUS_SXS_EARLY_DEACTIVATION                                      NtStatus = 0xC015000F
	STATUS_SXS_INVALID_DEACTIVATION                                    NtStatus = 0xC0150010
	STATUS_SXS_MULTIPLE_DEACTIVATION                                   NtStatus = 0xC0150011
	STATUS_SXS_SYSTEM_DEFAULT_ACTIVATION_CONTEXT_EMPTY                 NtStatus = 0xC0150012
	STATUS_SXS_PROCESS_TERMINATION_REQUESTED                           NtStatus = 0xC0150013
	STATUS_SXS_CORRUPT_ACTIVATION_STACK                                NtStatus = 0xC0150014
	STATUS_SXS_CORRUPTION                                              NtStatus = 0xC0150015
	STATUS_SXS_INVALID_IDENTITY_ATTRIBUTE_VALUE                        NtStatus = 0xC0150016
	STATUS_SXS_INVALID_IDENTITY_ATTRIBUTE_NAME                         NtStatus = 0xC0150017
	STATUS_SXS_IDENTITY_DUPLICATE_ATTRIBUTE                            NtStatus = 0xC0150018
	STATUS_SXS_IDENTITY_PARSE_ERROR                                    NtStatus = 0xC0150019
	STATUS_SXS_COMPONENT_STORE_CORRUPT                                 NtStatus = 0xC015001A
	STATUS_SXS_FILE_HASH_MISMATCH                                      NtStatus = 0xC015001B
	STATUS_SXS_MANIFEST_IDENTITY_SAME_BUT_CONTENTS_DIFFERENT           NtStatus = 0xC015001C
	STATUS_SXS_IDENTITIES_DIFFERENT                                    NtStatus = 0xC015001D
	STATUS_SXS_ASSEMBLY_IS_NOT_A_DEPLOYMENT                            NtStatus = 0xC015001E
	STATUS_SXS_FILE_NOT_PART_OF_ASSEMBLY                               NtStatus = 0xC015001F
	STATUS_ADVANCED_INSTALLER_FAILED                                   NtStatus = 0xC0150020
	STATUS_XML_ENCODING_MISMATCH                                       NtStatus = 0xC0150021
	STATUS_SXS_MANIFEST_TOO_BIG                                        NtStatus = 0xC0150022
	STATUS_SXS_SETTING_NOT_REGISTERED                                  NtStatus = 0xC0150023
	STATUS_SXS_TRANSACTION_CLOSURE_INCOMPLETE                          NtStatus = 0xC0150024
	STATUS_SMI_PRIMITIVE_INSTALLER_FAILED                              NtStatus = 0xC0150025
	STATUS_GENERIC_COMMAND_FAILED                                      NtStatus = 0xC0150026
	STATUS_SXS_FILE_HASH_MISSING                                       NtStatus = 0xC0150027
	STATUS_TRANSACTIONAL_CONFLICT                                      NtStatus = 0xC0190001
	STATUS_INVALID_TRANSACTION                                         NtStatus = 0xC0190002
	STATUS_TRANSACTION_NOT_ACTIVE                                      NtStatus = 0xC0190003
	STATUS_TM_INITIALIZATION_FAILED                                    NtStatus = 0xC0190004
	STATUS_RM_NOT_ACTIVE                                               NtStatus = 0xC0190005
	STATUS_RM_METADATA_CORRUPT                                         NtStatus = 0xC0190006
	STATUS_TRANSACTION_NOT_JOINED                                      NtStatus = 0xC0190007
	STATUS_DIRECTORY_NOT_RM                                            NtStatus = 0xC0190008
	STATUS_TRANSACTIONS_UNSUPPORTED_REMOTE                             NtStatus = 0xC019000A
	STATUS_LOG_RESIZE_INVALID_SIZE                                     NtStatus = 0xC019000B
	STATUS_REMOTE_FILE_VERSION_MISMATCH                                NtStatus = 0xC019000C
	STATUS_CRM_PROTOCOL_ALREADY_EXISTS                                 NtStatus = 0xC019000F
	STATUS_TRANSACTION_PROPAGATION_FAILED                              NtStatus = 0xC0190010
	STATUS_CRM_PROTOCOL_NOT_FOUND                                      NtStatus = 0xC0190011
	STATUS_TRANSACTION_SUPERIOR_EXISTS                                 NtStatus = 0xC0190012
	STATUS_TRANSACTION_REQUEST_NOT_VALID                               NtStatus = 0xC0190013
	STATUS_TRANSACTION_NOT_REQUESTED                                   NtStatus = 0xC0190014
	STATUS_TRANSACTION_ALREADY_ABORTED                                 NtStatus = 0xC0190015
	STATUS_TRANSACTION_ALREADY_COMMITTED                               NtStatus = 0xC0190016
	STATUS_TRANSACTION_INVALID_MARSHALL_BUFFER                         NtStatus = 0xC0190017
	STATUS_CURRENT_TRANSACTION_NOT_VALID                               NtStatus = 0xC0190018
	STATUS_LOG_GROWTH_FAILED                                           NtStatus = 0xC0190019
	STATUS_OBJECT_NO_LONGER_EXISTS                                     NtStatus = 0xC0190021
	STATUS_STREAM_MINIVERSION_NOT_FOUND                                NtStatus = 0xC0190022
	STATUS_STREAM_MINIVERSION_NOT_VALID                                NtStatus = 0xC0190023
	STATUS_MINIVERSION_INACCESSIBLE_FROM_SPECIFIED_TRANSACTION         NtStatus = 0xC0190024
	STATUS_CANT_OPEN_MINIVERSION_WITH_MODIFY_INTENT                    NtStatus = 0xC0190025
	STATUS_CANT_CREATE_MORE_STREAM_MINIVERSIONS                        NtStatus = 0xC0190026
	STATUS_HANDLE_NO_LONGER_VALID                                      NtStatus = 0xC0190028
	STATUS_LOG_CORRUPTION_DETECTED                                     NtStatus = 0xC0190030
	STATUS_RM_DISCONNECTED                                             NtStatus = 0xC0190032
	STATUS_ENLISTMENT_NOT_SUPERIOR                                     NtStatus = 0xC0190033
	STATUS_FILE_IDENTITY_NOT_PERSISTENT                                NtStatus = 0xC0190036
	STATUS_CANT_BREAK_TRANSACTIONAL_DEPENDENCY                         NtStatus = 0xC0190037
	STATUS_CANT_CROSS_RM_BOUNDARY                                      NtStatus = 0xC0190038
	STATUS_TXF_DIR_NOT_EMPTY                                           NtStatus = 0xC0190039
	STATUS_INDOUBT_TRANSACTIONS_EXIST                                  NtStatus = 0xC019003A
	STATUS_TM_VOLATILE                                                 NtStatus = 0xC019003B
	STATUS_ROLLBACK_TIMER_EXPIRED                                      NtStatus = 0xC019003C
	STATUS_TXF_ATTRIBUTE_CORRUPT                                       NtStatus = 0xC019003D
	STATUS_EFS_NOT_ALLOWED_IN_TRANSACTION                              NtStatus = 0xC019003E
	STATUS_TRANSACTIONAL_OPEN_NOT_ALLOWED                              NtStatus = 0xC019003F
	STATUS_TRANSACTED_MAPPING_UNSUPPORTED_REMOTE                       NtStatus = 0xC0190040
	STATUS_TRANSACTION_REQUIRED_PROMOTION                              NtStatus = 0xC0190043
	STATUS_CANNOT_EXECUTE_FILE_IN_TRANSACTION                          NtStatus = 0xC0190044
	STATUS_TRANSACTIONS_NOT_FROZEN                                     NtStatus = 0xC0190045
	STATUS_TRANSACTION_FREEZE_IN_PROGRESS                              NtStatus = 0xC0190046
	STATUS_NOT_SNAPSHOT_VOLUME                                         NtStatus = 0xC0190047
	STATUS_NO_SAVEPOINT_WITH_OPEN_FILES                                NtStatus = 0xC0190048
	STATUS_SPARSE_NOT_ALLOWED_IN_TRANSACTION                           NtStatus = 0xC0190049
	STATUS_TM_IDENTITY_MISMATCH                                        NtStatus = 0xC019004A
	STATUS_FLOATED_SECTION                                             NtStatus = 0xC019004B
	STATUS_CANNOT_ACCEPT_TRANSACTED_WORK                               NtStatus = 0xC019004C
	STATUS_CANNOT_ABORT_TRANSACTIONS                                   NtStatus = 0xC019004D
	STATUS_TRANSACTION_NOT_FOUND                                       NtStatus = 0xC019004E
	STATUS_RESOURCEMANAGER_NOT_FOUND                                   NtStatus = 0xC019004F
	STATUS_ENLISTMENT_NOT_FOUND                                        NtStatus = 0xC0190050
	STATUS_TRANSACTIONMANAGER_NOT_FOUND                                NtStatus = 0xC0190051
	STATUS_TRANSACTIONMANAGER_NOT_ONLINE                               NtStatus = 0xC0190052
	STATUS_TRANSACTIONMANAGER_RECOVERY_NAME_COLLISION                  NtStatus = 0xC0190053
	STATUS_TRANSACTION_NOT_ROOT                                        NtStatus = 0xC0190054
	STATUS_TRANSACTION_OBJECT_EXPIRED                                  NtStatus = 0xC0190055
	STATUS_COMPRESSION_NOT_ALLOWED_IN_TRANSACTION                      NtStatus = 0xC0190056
	STATUS_TRANSACTION_RESPONSE_NOT_ENLISTED                           NtStatus = 0xC0190057
	STATUS_TRANSACTION_RECORD_TOO_LONG                                 NtStatus = 0xC0190058
	STATUS_NO_LINK_TRACKING_IN_TRANSACTION                             NtStatus = 0xC0190059
	STATUS_OPERATION_NOT_SUPPORTED_IN_TRANSACTION                      NtStatus = 0xC019005A
	STATUS_TRANSACTION_INTEGRITY_VIOLATED                              NtStatus = 0xC019005B
	STATUS_EXPIRED_HANDLE                                              NtStatus = 0xC0190060
	STATUS_TRANSACTION_NOT_ENLISTED                                    NtStatus = 0xC0190061
	STATUS_LOG_SECTOR_INVALID                                          NtStatus = 0xC01A0001
	STATUS_LOG_SECTOR_PARITY_INVALID                                   NtStatus = 0xC01A0002
	STATUS_LOG_SECTOR_REMAPPED                                         NtStatus = 0xC01A0003
	STATUS_LOG_BLOCK_INCOMPLETE                                        NtStatus = 0xC01A0004
	STATUS_LOG_INVALID_RANGE                                           NtStatus = 0xC01A0005
	STATUS_LOG_BLOCKS_EXHAUSTED                                        NtStatus = 0xC01A0006
	STATUS_LOG_READ_CONTEXT_INVALID                                    NtStatus = 0xC01A0007
	STATUS_LOG_RESTART_INVALID                                         NtStatus = 0xC01A0008
	STATUS_LOG_BLOCK_VERSION                                           NtStatus = 0xC01A0009
	STATUS_LOG_BLOCK_INVALID                                           NtStatus = 0xC01A000A
	STATUS_LOG_READ_MODE_INVALID                                       NtStatus = 0xC01A000B
	STATUS_LOG_METADATA_CORRUPT                                        NtStatus = 0xC01A000D
	STATUS_LOG_METADATA_INVALID                                        NtStatus = 0xC01A000E
	STATUS_LOG_METADATA_INCONSISTENT                                   NtStatus = 0xC01A000F
	STATUS_LOG_RESERVATION_INVALID                                     NtStatus = 0xC01A0010
	STATUS_LOG_CANT_DELETE                                             NtStatus = 0xC01A0011
	STATUS_LOG_CONTAINER_LIMIT_EXCEEDED                                NtStatus = 0xC01A0012
	STATUS_LOG_START_OF_LOG                                            NtStatus = 0xC01A0013
	STATUS_LOG_POLICY_ALREADY_INSTALLED                                NtStatus = 0xC01A0014
	STATUS_LOG_POLICY_NOT_INSTALLED                                    NtStatus = 0xC01A0015
	STATUS_LOG_POLICY_INVALID                                          NtStatus = 0xC01A0016
	STATUS_LOG_POLICY_CONFLICT                                         NtStatus = 0xC01A0017
	STATUS_LOG_PINNED_ARCHIVE_TAIL                                     NtStatus = 0xC01A0018
	STATUS_LOG_RECORD_NONEXISTENT                                      NtStatus = 0xC01A0019
	STATUS_LOG_RECORDS_RESERVED_INVALID                                NtStatus = 0xC01A001A
	STATUS_LOG_SPACE_RESERVED_INVALID                                  NtStatus = 0xC01A001B
	STATUS_LOG_TAIL_INVALID                                            NtStatus = 0xC01A001C
	STATUS_LOG_FULL                                                    NtStatus = 0xC01A001D
	STATUS_LOG_MULTIPLEXED                                             NtStatus = 0xC01A001E
	STATUS_LOG_DEDICATED                                               NtStatus = 0xC01A001F
	STATUS_LOG_ARCHIVE_NOT_IN_PROGRESS                                 NtStatus = 0xC01A0020
	STATUS_LOG_ARCHIVE_IN_PROGRESS                                     NtStatus = 0xC01A0021
	STATUS_LOG_EPHEMERAL                                               NtStatus = 0xC01A0022
	STATUS_LOG_NOT_ENOUGH_CONTAINERS                                   NtStatus = 0xC01A0023
	STATUS_LOG_CLIENT_ALREADY_REGISTERED                               NtStatus = 0xC01A0024
	STATUS_LOG_CLIENT_NOT_REGISTERED                                   NtStatus = 0xC01A0025
	STATUS_LOG_FULL_HANDLER_IN_PROGRESS                                NtStatus = 0xC01A0026
	STATUS_LOG_CONTAINER_READ_FAILED                                   NtStatus = 0xC01A0027
	STATUS_LOG_CONTAINER_WRITE_FAILED                                  NtStatus = 0xC01A0028
	STATUS_LOG_CONTAINER_OPEN_FAILED                                   NtStatus = 0xC01A0029
	STATUS_LOG_CONTAINER_STATE_INVALID                                 NtStatus = 0xC01A002A
	STATUS_LOG_STATE_INVALID                                           NtStatus = 0xC01A002B
	STATUS_LOG_PINNED                                                  NtStatus = 0xC01A002C
	STATUS_LOG_METADATA_FLUSH_FAILED                                   NtStatus = 0xC01A002D
	STATUS_LOG_INCONSISTENT_SECURITY                                   NtStatus = 0xC01A002E
	STATUS_LOG_APPENDED_FLUSH_FAILED                                   NtStatus = 0xC01A002F
	STATUS_LOG_PINNED_RESERVATION                                      NtStatus = 0xC01A0030
	STATUS_VIDEO_HUNG_DISPLAY_DRIVER_THREAD                            NtStatus = 0xC01B00EA
	STATUS_FLT_NO_HANDLER_DEFINED                                      NtStatus = 0xC01C0001
	STATUS_FLT_CONTEXT_ALREADY_DEFINED                                 NtStatus = 0xC01C0002
	STATUS_FLT_INVALID_ASYNCHRONOUS_REQUEST                            NtStatus = 0xC01C0003
	STATUS_FLT_DISALLOW_FAST_IO                                        NtStatus = 0xC01C0004
	STATUS_FLT_INVALID_NAME_REQUEST                                    NtStatus = 0xC01C0005
	STATUS_FLT_NOT_SAFE_TO_POST_OPERATION                              NtStatus = 0xC01C0006
	STATUS_FLT_NOT_INITIALIZED                                         NtStatus = 0xC01C0007
	STATUS_FLT_FILTER_NOT_READY                                        NtStatus = 0xC01C0008
	STATUS_FLT_POST_OPERATION_CLEANUP                                  NtStatus = 0xC01C0009
	STATUS_FLT_INTERNAL_ERROR                                          NtStatus = 0xC01C000A
	STATUS_FLT_DELETING_OBJECT                                         NtStatus = 0xC01C000B
	STATUS_FLT_MUST_BE_NONPAGED_POOL                                   NtStatus = 0xC01C000C
	STATUS_FLT_DUPLICATE_ENTRY                                         NtStatus = 0xC01C000D
	STATUS_FLT_CBDQ_DISABLED                                           NtStatus = 0xC01C000E
	STATUS_FLT_DO_NOT_ATTACH                                           NtStatus = 0xC01C000F
	STATUS_FLT_DO_NOT_DETACH                                           NtStatus = 0xC01C0010
	STATUS_FLT_INSTANCE_ALTITUDE_COLLISION                             NtStatus = 0xC01C0011
	STATUS_FLT_INSTANCE_NAME_COLLISION                                 NtStatus = 0xC01C0012
	STATUS_FLT_FILTER_NOT_FOUND                                        NtStatus = 0xC01C0013
	STATUS_FLT_VOLUME_NOT_FOUND                                        NtStatus = 0xC01C0014
	STATUS_FLT_INSTANCE_NOT_FOUND                                      NtStatus = 0xC01C0015
	STATUS_FLT_CONTEXT_ALLOCATION_NOT_FOUND                            NtStatus = 0xC01C0016
	STATUS_FLT_INVALID_CONTEXT_REGISTRATION                            NtStatus = 0xC01C0017
	STATUS_FLT_NAME_CACHE_MISS                                         NtStatus = 0xC01C0018
	STATUS_FLT_NO_DEVICE_OBJECT                                        NtStatus = 0xC01C0019
	STATUS_FLT_VOLUME_ALREADY_MOUNTED                                  NtStatus = 0xC01C001A
	STATUS_FLT_ALREADY_ENLISTED                                        NtStatus = 0xC01C001B
	STATUS_FLT_CONTEXT_ALREADY_LINKED                                  NtStatus = 0xC01C001C
	STATUS_FLT_NO_WAITER_FOR_REPLY                                     NtStatus = 0xC01C0020
	STATUS_MONITOR_NO_DESCRIPTOR                                       NtStatus = 0xC01D0001
	STATUS_MONITOR_UNKNOWN_DESCRIPTOR_FORMAT                           NtStatus = 0xC01D0002
	STATUS_MONITOR_INVALID_DESCRIPTOR_CHECKSUM                         NtStatus = 0xC01D0003
	STATUS_MONITOR_INVALID_STANDARD_TIMING_BLOCK                       NtStatus = 0xC01D0004
	STATUS_MONITOR_WMI_DATABLOCK_REGISTRATION_FAILED                   NtStatus = 0xC01D0005
	STATUS_MONITOR_INVALID_SERIAL_NUMBER_MONDSC_BLOCK                  NtStatus = 0xC01D0006
	STATUS_MONITOR_INVALID_USER_FRIENDLY_MONDSC_BLOCK                  NtStatus = 0xC01D0007
	STATUS_MONITOR_NO_MORE_DESCRIPTOR_DATA                             NtStatus = 0xC01D0008
	STATUS_MONITOR_INVALID_DETAILED_TIMING_BLOCK                       NtStatus = 0xC01D0009
	STATUS_MONITOR_INVALID_MANUFACTURE_DATE                            NtStatus = 0xC01D000A
	STATUS_GRAPHICS_NOT_EXCLUSIVE_MODE_OWNER                           NtStatus = 0xC01E0000
	STATUS_GRAPHICS_INSUFFICIENT_DMA_BUFFER                            NtStatus = 0xC01E0001
	STATUS_GRAPHICS_INVALID_DISPLAY_ADAPTER                            NtStatus = 0xC01E0002
	STATUS_GRAPHICS_ADAPTER_WAS_RESET                                  NtStatus = 0xC01E0003
	STATUS_GRAPHICS_INVALID_DRIVER_MODEL                               NtStatus = 0xC01E0004
	STATUS_GRAPHICS_PRESENT_MODE_CHANGED                               NtStatus = 0xC01E0005
	STATUS_GRAPHICS_PRESENT_OCCLUDED                                   NtStatus = 0xC01E0006
	STATUS_GRAPHICS_PRESENT_DENIED                                     NtStatus = 0xC01E0007
	STATUS_GRAPHICS_CANNOTCOLORCONVERT                                 NtStatus = 0xC01E0008
	STATUS_GRAPHICS_PRESENT_REDIRECTION_DISABLED                       NtStatus = 0xC01E000B
	STATUS_GRAPHICS_PRESENT_UNOCCLUDED                                 NtStatus = 0xC01E000C
	STATUS_GRAPHICS_NO_VIDEO_MEMORY                                    NtStatus = 0xC01E0100
	STATUS_GRAPHICS_CANT_LOCK_MEMORY                                   NtStatus = 0xC01E0101
	STATUS_GRAPHICS_ALLOCATION_BUSY                                    NtStatus = 0xC01E0102
	STATUS_GRAPHICS_TOO_MANY_REFERENCES                                NtStatus = 0xC01E0103
	STATUS_GRAPHICS_TRY_AGAIN_LATER                                    NtStatus = 0xC01E0104
	STATUS_GRAPHICS_TRY_AGAIN_NOW                                      NtStatus = 0xC01E0105
	STATUS_GRAPHICS_ALLOCATION_INVALID                                 NtStatus = 0xC01E0106
	STATUS_GRAPHICS_UNSWIZZLING_APERTURE_UNAVAILABLE                   NtStatus = 0xC01E0107
	STATUS_GRAPHICS_UNSWIZZLING_APERTURE_UNSUPPORTED                   NtStatus = 0xC01E0108
	STATUS_GRAPHICS_CANT_EVICT_PINNED_ALLOCATION                       NtStatus = 0xC01E0109
	STATUS_GRAPHICS_INVALID_ALLOCATION_USAGE                           NtStatus = 0xC01E0110
	STATUS_GRAPHICS_CANT_RENDER_LOCKED_ALLOCATION                      NtStatus = 0xC01E0111
	STATUS_GRAPHICS_ALLOCATION_CLOSED                                  NtStatus = 0xC01E0112
	STATUS_GRAPHICS_INVALID_ALLOCATION_INSTANCE                        NtStatus = 0xC01E0113
	STATUS_GRAPHICS_INVALID_ALLOCATION_HANDLE                          NtStatus = 0xC01E0114
	STATUS_GRAPHICS_WRONG_ALLOCATION_DEVICE                            NtStatus = 0xC01E0115
	STATUS_GRAPHICS_ALLOCATION_CONTENT_LOST                            NtStatus = 0xC01E0116
	STATUS_GRAPHICS_GPU_EXCEPTION_ON_DEVICE                            NtStatus = 0xC01E0200
	STATUS_GRAPHICS_INVALID_VIDPN_TOPOLOGY                             NtStatus = 0xC01E0300
	STATUS_GRAPHICS_VIDPN_TOPOLOGY_NOT_SUPPORTED                       NtStatus = 0xC01E0301
	STATUS_GRAPHICS_VIDPN_TOPOLOGY_CURRENTLY_NOT_SUPPORTED             NtStatus = 0xC01E0302
	STATUS_GRAPHICS_INVALID_VIDPN                                      NtStatus = 0xC01E0303
	STATUS_GRAPHICS_INVALID_VIDEO_PRESENT_SOURCE                       NtStatus = 0xC01E0304
	STATUS_GRAPHICS_INVALID_VIDEO_PRESENT_TARGET                       NtStatus = 0xC01E0305
	STATUS_GRAPHICS_VIDPN_MODALITY_NOT_SUPPORTED                       NtStatus = 0xC01E0306
	STATUS_GRAPHICS_INVALID_VIDPN_SOURCEMODESET                        NtStatus = 0xC01E0308
	STATUS_GRAPHICS_INVALID_VIDPN_TARGETMODESET                        NtStatus = 0xC01E0309
	STATUS_GRAPHICS_INVALID_FREQUENCY                                  NtStatus = 0xC01E030A
	STATUS_GRAPHICS_INVALID_ACTIVE_REGION                              NtStatus = 0xC01E030B
	STATUS_GRAPHICS_INVALID_TOTAL_REGION                               NtStatus = 0xC01E030C
	STATUS_GRAPHICS_INVALID_VIDEO_PRESENT_SOURCE_MODE                  NtStatus = 0xC01E0310
	STATUS_GRAPHICS_INVALID_VIDEO_PRESENT_TARGET_MODE                  NtStatus = 0xC01E0311
	STATUS_GRAPHICS_PINNED_MODE_MUST_REMAIN_IN_SET                     NtStatus = 0xC01E0312
	STATUS_GRAPHICS_PATH_ALREADY_IN_TOPOLOGY                           NtStatus = 0xC01E0313
	STATUS_GRAPHICS_MODE_ALREADY_IN_MODESET                            NtStatus = 0xC01E0314
	STATUS_GRAPHICS_INVALID_VIDEOPRESENTSOURCESET                      NtStatus = 0xC01E0315
	STATUS_GRAPHICS_INVALID_VIDEOPRESENTTARGETSET                      NtStatus = 0xC01E0316
	STATUS_GRAPHICS_SOURCE_ALREADY_IN_SET                              NtStatus = 0xC01E0317
	STATUS_GRAPHICS_TARGET_ALREADY_IN_SET                              NtStatus = 0xC01E0318
	STATUS_GRAPHICS_INVALID_VIDPN_PRESENT_PATH                         NtStatus = 0xC01E0319
	STATUS_GRAPHICS_NO_RECOMMENDED_VIDPN_TOPOLOGY                      NtStatus = 0xC01E031A
	STATUS_GRAPHICS_INVALID_MONITOR_FREQUENCYRANGESET                  NtStatus = 0xC01E031B
	STATUS_GRAPHICS_INVALID_MONITOR_FREQUENCYRANGE                     NtStatus = 0xC01E031C
	STATUS_GRAPHICS_FREQUENCYRANGE_NOT_IN_SET                          NtStatus = 0xC01E031D
	STATUS_GRAPHICS_FREQUENCYRANGE_ALREADY_IN_SET                      NtStatus = 0xC01E031F
	STATUS_GRAPHICS_STALE_MODESET                                      NtStatus = 0xC01E0320
	STATUS_GRAPHICS_INVALID_MONITOR_SOURCEMODESET                      NtStatus = 0xC01E0321
	STATUS_GRAPHICS_INVALID_MONITOR_SOURCE_MODE                        NtStatus = 0xC01E0322
	STATUS_GRAPHICS_NO_RECOMMENDED_FUNCTIONAL_VIDPN                    NtStatus = 0xC01E0323
	STATUS_GRAPHICS_MODE_ID_MUST_BE_UNIQUE                             NtStatus = 0xC01E0324
	STATUS_GRAPHICS_EMPTY_ADAPTER_MONITOR_MODE_SUPPORT_INTERSECTION    NtStatus = 0xC01E0325
	STATUS_GRAPHICS_VIDEO_PRESENT_TARGETS_LESS_THAN_SOURCES            NtStatus = 0xC01E0326
	STATUS_GRAPHICS_PATH_NOT_IN_TOPOLOGY                               NtStatus = 0xC01E0327
	STATUS_GRAPHICS_ADAPTER_MUST_HAVE_AT_LEAST_ONE_SOURCE              NtStatus = 0xC01E0328
	STATUS_GRAPHICS_ADAPTER_MUST_HAVE_AT_LEAST_ONE_TARGET              NtStatus = 0xC01E0329
	STATUS_GRAPHICS_INVALID_MONITORDESCRIPTORSET                       NtStatus = 0xC01E032A
	STATUS_GRAPHICS_INVALID_MONITORDESCRIPTOR                          NtStatus = 0xC01E032B
	STATUS_GRAPHICS_MONITORDESCRIPTOR_NOT_IN_SET                       NtStatus = 0xC01E032C
	STATUS_GRAPHICS_MONITORDESCRIPTOR_ALREADY_IN_SET                   NtStatus = 0xC01E032D
	STATUS_GRAPHICS_MONITORDESCRIPTOR_ID_MUST_BE_UNIQUE                NtStatus = 0xC01E032E
	STATUS_GRAPHICS_INVALID_VIDPN_TARGET_SUBSET_TYPE                   NtStatus = 0xC01E032F
	STATUS_GRAPHICS_RESOURCES_NOT_RELATED                              NtStatus = 0xC01E0330
	STATUS_GRAPHICS_SOURCE_ID_MUST_BE_UNIQUE                           NtStatus = 0xC01E0331
	STATUS_GRAPHICS_TARGET_ID_MUST_BE_UNIQUE                           NtStatus = 0xC01E0332
	STATUS_GRAPHICS_NO_AVAILABLE_VIDPN_TARGET                          NtStatus = 0xC01E0333
	STATUS_GRAPHICS_MONITOR_COULD_NOT_BE_ASSOCIATED_WITH_ADAPTER       NtStatus = 0xC01E0334
	STATUS_GRAPHICS_NO_VIDPNMGR                                        NtStatus = 0xC01E0335
	STATUS_GRAPHICS_NO_ACTIVE_VIDPN                                    NtStatus = 0xC01E0336
	STATUS_GRAPHICS_STALE_VIDPN_TOPOLOGY                               NtStatus = 0xC01E0337
	STATUS_GRAPHICS_MONITOR_NOT_CONNECTED                              NtStatus = 0xC01E0338
	STATUS_GRAPHICS_SOURCE_NOT_IN_TOPOLOGY                             NtStatus = 0xC01E0339
	STATUS_GRAPHICS_INVALID_PRIMARYSURFACE_SIZE                        NtStatus = 0xC01E033A
	STATUS_GRAPHICS_INVALID_VISIBLEREGION_SIZE                         NtStatus = 0xC01E033B
	STATUS_GRAPHICS_INVALID_STRIDE                                     NtStatus = 0xC01E033C
	STATUS_GRAPHICS_INVALID_PIXELFORMAT                                NtStatus = 0xC01E033D
	STATUS_GRAPHICS_INVALID_COLORBASIS                                 NtStatus = 0xC01E033E
	STATUS_GRAPHICS_INVALID_PIXELVALUEACCESSMODE                       NtStatus = 0xC01E033F
	STATUS_GRAPHICS_TARGET_NOT_IN_TOPOLOGY                             NtStatus = 0xC01E0340
	STATUS_GRAPHICS_NO_DISPLAY_MODE_MANAGEMENT_SUPPORT                 NtStatus = 0xC01E0341
	STATUS_GRAPHICS_VIDPN_SOURCE_IN_USE                                NtStatus = 0xC01E0342
	STATUS_GRAPHICS_CANT_ACCESS_ACTIVE_VIDPN                           NtStatus = 0xC01E0343
	STATUS_GRAPHICS_INVALID_PATH_IMPORTANCE_ORDINAL                    NtStatus = 0xC01E0344
	STATUS_GRAPHICS_INVALID_PATH_CONTENT_GEOMETRY_TRANSFORMATION       NtStatus = 0xC01E0345
	STATUS_GRAPHICS_PATH_CONTENT_GEOMETRY_TRANSFORMATION_NOT_SUPPORTED NtStatus = 0xC01E0346
	STATUS_GRAPHICS_INVALID_GAMMA_RAMP                                 NtStatus = 0xC01E0347
	STATUS_GRAPHICS_GAMMA_RAMP_NOT_SUPPORTED                           NtStatus = 0xC01E0348
	STATUS_GRAPHICS_MULTISAMPLING_NOT_SUPPORTED                        NtStatus = 0xC01E0349
	STATUS_GRAPHICS_MODE_NOT_IN_MODESET                                NtStatus = 0xC01E034A
	STATUS_GRAPHICS_INVALID_VIDPN_TOPOLOGY_RECOMMENDATION_REASON       NtStatus = 0xC01E034D
	STATUS_GRAPHICS_INVALID_PATH_CONTENT_TYPE                          NtStatus = 0xC01E034E
	STATUS_GRAPHICS_INVALID_COPYPROTECTION_TYPE                        NtStatus = 0xC01E034F
	STATUS_GRAPHICS_UNASSIGNED_MODESET_ALREADY_EXISTS                  NtStatus = 0xC01E0350
	STATUS_GRAPHICS_INVALID_SCANLINE_ORDERING                          NtStatus = 0xC01E0352
	STATUS_GRAPHICS_TOPOLOGY_CHANGES_NOT_ALLOWED                       NtStatus = 0xC01E0353
	STATUS_GRAPHICS_NO_AVAILABLE_IMPORTANCE_ORDINALS                   NtStatus = 0xC01E0354
	STATUS_GRAPHICS_INCOMPATIBLE_PRIVATE_FORMAT                        NtStatus = 0xC01E0355
	STATUS_GRAPHICS_INVALID_MODE_PRUNING_ALGORITHM                     NtStatus = 0xC01E0356
	STATUS_GRAPHICS_INVALID_MONITOR_CAPABILITY_ORIGIN                  NtStatus = 0xC01E0357
	STATUS_GRAPHICS_INVALID_MONITOR_FREQUENCYRANGE_CONSTRAINT          NtStatus = 0xC01E0358
	STATUS_GRAPHICS_MAX_NUM_PATHS_REACHED                              NtStatus = 0xC01E0359
	STATUS_GRAPHICS_CANCEL_VIDPN_TOPOLOGY_AUGMENTATION                 NtStatus = 0xC01E035A
	STATUS_GRAPHICS_INVALID_CLIENT_TYPE                                NtStatus = 0xC01E035B
	STATUS_GRAPHICS_CLIENTVIDPN_NOT_SET                                NtStatus = 0xC01E035C
	STATUS_GRAPHICS_SPECIFIED_CHILD_ALREADY_CONNECTED                  NtStatus = 0xC01E0400
	STATUS_GRAPHICS_CHILD_DESCRIPTOR_NOT_SUPPORTED                     NtStatus = 0xC01E0401
	STATUS_GRAPHICS_NOT_A_LINKED_ADAPTER                               NtStatus = 0xC01E0430
	STATUS_GRAPHICS_LEADLINK_NOT_ENUMERATED                            NtStatus = 0xC01E0431
	STATUS_GRAPHICS_CHAINLINKS_NOT_ENUMERATED                          NtStatus = 0xC01E0432
	STATUS_GRAPHICS_ADAPTER_CHAIN_NOT_READY                            NtStatus = 0xC01E0433
	STATUS_GRAPHICS_CHAINLINKS_NOT_STARTED                             NtStatus = 0xC01E0434
	STATUS_GRAPHICS_CHAINLINKS_NOT_POWERED_ON                          NtStatus = 0xC01E0435
	STATUS_GRAPHICS_INCONSISTENT_DEVICE_LINK_STATE                     NtStatus = 0xC01E0436
	STATUS_GRAPHICS_NOT_POST_DEVICE_DRIVER                             NtStatus = 0xC01E0438
	STATUS_GRAPHICS_ADAPTER_ACCESS_NOT_EXCLUDED                        NtStatus = 0xC01E043B
	STATUS_GRAPHICS_OPM_NOT_SUPPORTED                                  NtStatus = 0xC01E0500
	STATUS_GRAPHICS_COPP_NOT_SUPPORTED                                 NtStatus = 0xC01E0501
	STATUS_GRAPHICS_UAB_NOT_SUPPORTED                                  NtStatus = 0xC01E0502
	STATUS_GRAPHICS_OPM_INVALID_ENCRYPTED_PARAMETERS                   NtStatus = 0xC01E0503
	STATUS_GRAPHICS_OPM_PARAMETER_ARRAY_TOO_SMALL                      NtStatus = 0xC01E0504
	STATUS_GRAPHICS_OPM_NO_PROTECTED_OUTPUTS_EXIST                     NtStatus = 0xC01E0505
	STATUS_GRAPHICS_PVP_NO_DISPLAY_DEVICE_CORRESPONDS_TO_NAME          NtStatus = 0xC01E0506
	STATUS_GRAPHICS_PVP_DISPLAY_DEVICE_NOT_ATTACHED_TO_DESKTOP         NtStatus = 0xC01E0507
	STATUS_GRAPHICS_PVP_MIRRORING_DEVICES_NOT_SUPPORTED                NtStatus = 0xC01E0508
	STATUS_GRAPHICS_OPM_INVALID_POINTER                                NtStatus = 0xC01E050A
	STATUS_GRAPHICS_OPM_INTERNAL_ERROR                                 NtStatus = 0xC01E050B
	STATUS_GRAPHICS_OPM_INVALID_HANDLE                                 NtStatus = 0xC01E050C
	STATUS_GRAPHICS_PVP_NO_MONITORS_CORRESPOND_TO_DISPLAY_DEVICE       NtStatus = 0xC01E050D
	STATUS_GRAPHICS_PVP_INVALID_CERTIFICATE_LENGTH                     NtStatus = 0xC01E050E
	STATUS_GRAPHICS_OPM_SPANNING_MODE_ENABLED                          NtStatus = 0xC01E050F
	STATUS_GRAPHICS_OPM_THEATER_MODE_ENABLED                           NtStatus = 0xC01E0510
	STATUS_GRAPHICS_PVP_HFS_FAILED                                     NtStatus = 0xC01E0511
	STATUS_GRAPHICS_OPM_INVALID_SRM                                    NtStatus = 0xC01E0512
	STATUS_GRAPHICS_OPM_OUTPUT_DOES_NOT_SUPPORT_HDCP                   NtStatus = 0xC01E0513
	STATUS_GRAPHICS_OPM_OUTPUT_DOES_NOT_SUPPORT_ACP                    NtStatus = 0xC01E0514
	STATUS_GRAPHICS_OPM_OUTPUT_DOES_NOT_SUPPORT_CGMSA                  NtStatus = 0xC01E0515
	STATUS_GRAPHICS_OPM_HDCP_SRM_NEVER_SET                             NtStatus = 0xC01E0516
	STATUS_GRAPHICS_OPM_RESOLUTION_TOO_HIGH                            NtStatus = 0xC01E0517
	STATUS_GRAPHICS_OPM_ALL_HDCP_HARDWARE_ALREADY_IN_USE               NtStatus = 0xC01E0518
	STATUS_GRAPHICS_OPM_PROTECTED_OUTPUT_NO_LONGER_EXISTS              NtStatus = 0xC01E051A
	STATUS_GRAPHICS_OPM_SESSION_TYPE_CHANGE_IN_PROGRESS                NtStatus = 0xC01E051B
	STATUS_GRAPHICS_OPM_PROTECTED_OUTPUT_DOES_NOT_HAVE_COPP_SEMANTICS  NtStatus = 0xC01E051C
	STATUS_GRAPHICS_OPM_INVALID_INFORMATION_REQUEST                    NtStatus = 0xC01E051D
	STATUS_GRAPHICS_OPM_DRIVER_INTERNAL_ERROR                          NtStatus = 0xC01E051E
	STATUS_GRAPHICS_OPM_PROTECTED_OUTPUT_DOES_NOT_HAVE_OPM_SEMANTICS   NtStatus = 0xC01E051F
	STATUS_GRAPHICS_OPM_SIGNALING_NOT_SUPPORTED                        NtStatus = 0xC01E0520
	STATUS_GRAPHICS_OPM_INVALID_CONFIGURATION_REQUEST                  NtStatus = 0xC01E0521
	STATUS_GRAPHICS_I2C_NOT_SUPPORTED                                  NtStatus = 0xC01E0580
	STATUS_GRAPHICS_I2C_DEVICE_DOES_NOT_EXIST                          NtStatus = 0xC01E0581
	STATUS_GRAPHICS_I2C_ERROR_TRANSMITTING_DATA                        NtStatus = 0xC01E0582
	STATUS_GRAPHICS_I2C_ERROR_RECEIVING_DATA                           NtStatus = 0xC01E0583
	STATUS_GRAPHICS_DDCCI_VCP_NOT_SUPPORTED                            NtStatus = 0xC01E0584
	STATUS_GRAPHICS_DDCCI_INVALID_DATA                                 NtStatus = 0xC01E0585
	STATUS_GRAPHICS_DDCCI_MONITOR_RETURNED_INVALID_TIMING_STATUS_BYTE  NtStatus = 0xC01E0586
	STATUS_GRAPHICS_DDCCI_INVALID_CAPABILITIES_STRING                  NtStatus = 0xC01E0587
	STATUS_GRAPHICS_MCA_INTERNAL_ERROR                                 NtStatus = 0xC01E0588
	STATUS_GRAPHICS_DDCCI_INVALID_MESSAGE_COMMAND                      NtStatus = 0xC01E0589
	STATUS_GRAPHICS_DDCCI_INVALID_MESSAGE_LENGTH                       NtStatus = 0xC01E058A
	STATUS_GRAPHICS_DDCCI_INVALID_MESSAGE_CHECKSUM                     NtStatus = 0xC01E058B
	STATUS_GRAPHICS_INVALID_PHYSICAL_MONITOR_HANDLE                    NtStatus = 0xC01E058C
	STATUS_GRAPHICS_MONITOR_NO_LONGER_EXISTS                           NtStatus = 0xC01E058D
	STATUS_GRAPHICS_ONLY_CONSOLE_SESSION_SUPPORTED                     NtStatus = 0xC01E05E0
	STATUS_GRAPHICS_NO_DISPLAY_DEVICE_CORRESPONDS_TO_NAME              NtStatus = 0xC01E05E1
	STATUS_GRAPHICS_DISPLAY_DEVICE_NOT_ATTACHED_TO_DESKTOP             NtStatus = 0xC01E05E2
	STATUS_GRAPHICS_MIRRORING_DEVICES_NOT_SUPPORTED                    NtStatus = 0xC01E05E3
	STATUS_GRAPHICS_INVALID_POINTER                                    NtStatus = 0xC01E05E4
	STATUS_GRAPHICS_NO_MONITORS_CORRESPOND_TO_DISPLAY_DEVICE           NtStatus = 0xC01E05E5
	STATUS_GRAPHICS_PARAMETER_ARRAY_TOO_SMALL                          NtStatus = 0xC01E05E6
	STATUS_GRAPHICS_INTERNAL_ERROR                                     NtStatus = 0xC01E05E7
	STATUS_GRAPHICS_SESSION_TYPE_CHANGE_IN_PROGRESS                    NtStatus = 0xC01E05E8
	STATUS_FVE_LOCKED_VOLUME                                           NtStatus = 0xC0210000
	STATUS_FVE_NOT_ENCRYPTED                                           NtStatus = 0xC0210001
	STATUS_FVE_BAD_INFORMATION                                         NtStatus = 0xC0210002
	STATUS_FVE_TOO_SMALL                                               NtStatus = 0xC0210003
	STATUS_FVE_FAILED_WRONG_FS                                         NtStatus = 0xC0210004
	STATUS_FVE_FAILED_BAD_FS                                           NtStatus = 0xC0210005
	STATUS_FVE_FS_NOT_EXTENDED                                         NtStatus = 0xC0210006
	STATUS_FVE_FS_MOUNTED                                              NtStatus = 0xC0210007
	STATUS_FVE_NO_LICENSE                                              NtStatus = 0xC0210008
	STATUS_FVE_ACTION_NOT_ALLOWED                                      NtStatus = 0xC0210009
	STATUS_FVE_BAD_DATA                                                NtStatus = 0xC021000A
	STATUS_FVE_VOLUME_NOT_BOUND                                        NtStatus = 0xC021000B
	STATUS_FVE_NOT_DATA_VOLUME                                         NtStatus = 0xC021000C
	STATUS_FVE_CONV_READ_ERROR                                         NtStatus = 0xC021000D
	STATUS_FVE_CONV_WRITE_ERROR                                        NtStatus = 0xC021000E
	STATUS_FVE_OVERLAPPED_UPDATE                                       NtStatus = 0xC021000F
	STATUS_FVE_FAILED_SECTOR_SIZE                                      NtStatus = 0xC0210010
	STATUS_FVE_FAILED_AUTHENTICATION                                   NtStatus = 0xC0210011
	STATUS_FVE_NOT_OS_VOLUME                                           NtStatus = 0xC0210012
	STATUS_FVE_KEYFILE_NOT_FOUND                                       NtStatus = 0xC0210013
	STATUS_FVE_KEYFILE_INVALID                                         NtStatus = 0xC0210014
	STATUS_FVE_KEYFILE_NO_VMK                                          NtStatus = 0xC0210015
	STATUS_FVE_TPM_DISABLED                                            NtStatus = 0xC0210016
	STATUS_FVE_TPM_SRK_AUTH_NOT_ZERO                                   NtStatus = 0xC0210017
	STATUS_FVE_TPM_INVALID_PCR                                         NtStatus = 0xC0210018
	STATUS_FVE_TPM_NO_VMK                                              NtStatus = 0xC0210019
	STATUS_FVE_PIN_INVALID                                             NtStatus = 0xC021001A
	STATUS_FVE_AUTH_INVALID_APPLICATION                                NtStatus = 0xC021001B
	STATUS_FVE_AUTH_INVALID_CONFIG                                     NtStatus = 0xC021001C
	STATUS_FVE_DEBUGGER_ENABLED                                        NtStatus = 0xC021001D
	STATUS_FVE_DRY_RUN_FAILED                                          NtStatus = 0xC021001E
	STATUS_FVE_BAD_METADATA_POINTER                                    NtStatus = 0xC021001F
	STATUS_FVE_OLD_METADATA_COPY                                       NtStatus = 0xC0210020
	STATUS_FVE_REBOOT_REQUIRED                                         NtStatus = 0xC0210021
	STATUS_FVE_RAW_ACCESS                                              NtStatus = 0xC0210022
	STATUS_FVE_RAW_BLOCKED                                             NtStatus = 0xC0210023
	STATUS_FVE_NO_FEATURE_LICENSE                                      NtStatus = 0xC0210026
	STATUS_FVE_POLICY_USER_DISABLE_RDV_NOT_ALLOWED                     NtStatus = 0xC0210027
	STATUS_FVE_CONV_RECOVERY_FAILED                                    NtStatus = 0xC0210028
	STATUS_FVE_VIRTUALIZED_SPACE_TOO_BIG                               NtStatus = 0xC0210029
	STATUS_FVE_VOLUME_TOO_SMALL                                        NtStatus = 0xC0210030
	STATUS_FWP_CALLOUT_NOT_FOUND                                       NtStatus = 0xC0220001
	STATUS_FWP_CONDITION_NOT_FOUND                                     NtStatus = 0xC0220002
	STATUS_FWP_FILTER_NOT_FOUND                                        NtStatus = 0xC0220003
	STATUS_FWP_LAYER_NOT_FOUND                                         NtStatus = 0xC0220004
	STATUS_FWP_PROVIDER_NOT_FOUND                                      NtStatus = 0xC0220005
	STATUS_FWP_PROVIDER_CONTEXT_NOT_FOUND                              NtStatus = 0xC0220006
	STATUS_FWP_SUBLAYER_NOT_FOUND                                      NtStatus = 0xC0220007
	STATUS_FWP_NOT_FOUND                                               NtStatus = 0xC0220008
	STATUS_FWP_ALREADY_EXISTS                                          NtStatus = 0xC0220009
	STATUS_FWP_IN_USE                                                  NtStatus = 0xC022000A
	STATUS_FWP_DYNAMIC_SESSION_IN_PROGRESS                             NtStatus = 0xC022000B
	STATUS_FWP_WRONG_SESSION                                           NtStatus = 0xC022000C
	STATUS_FWP_NO_TXN_IN_PROGRESS                                      NtStatus = 0xC022000D
	STATUS_FWP_TXN_IN_PROGRESS                                         NtStatus = 0xC022000E
	STATUS_FWP_TXN_ABORTED                                             NtStatus = 0xC022000F
	STATUS_FWP_SESSION_ABORTED                                         NtStatus = 0xC0220010
	STATUS_FWP_INCOMPATIBLE_TXN                                        NtStatus = 0xC0220011
	STATUS_FWP_TIMEOUT                                                 NtStatus = 0xC0220012
	STATUS_FWP_NET_EVENTS_DISABLED                                     NtStatus = 0xC0220013
	STATUS_FWP_INCOMPATIBLE_LAYER                                      NtStatus = 0xC0220014
	STATUS_FWP_KM_CLIENTS_ONLY                                         NtStatus = 0xC0220015
	STATUS_FWP_LIFETIME_MISMATCH                                       NtStatus = 0xC0220016
	STATUS_FWP_BUILTIN_OBJECT                                          NtStatus = 0xC0220017
	STATUS_FWP_TOO_MANY_BOOTTIME_FILTERS                               NtStatus = 0xC0220018
	STATUS_FWP_TOO_MANY_CALLOUTS                                       NtStatus = 0xC0220018
	STATUS_FWP_NOTIFICATION_DROPPED                                    NtStatus = 0xC0220019
	STATUS_FWP_TRAFFIC_MISMATCH                                        NtStatus = 0xC022001A
	STATUS_FWP_INCOMPATIBLE_SA_STATE                                   NtStatus = 0xC022001B
	STATUS_FWP_NULL_POINTER                                            NtStatus = 0xC022001C
	STATUS_FWP_INVALID_ENUMERATOR                                      NtStatus = 0xC022001D
	STATUS_FWP_INVALID_FLAGS                                           NtStatus = 0xC022001E
	STATUS_FWP_INVALID_NET_MASK                                        NtStatus = 0xC022001F
	STATUS_FWP_INVALID_RANGE                                           NtStatus = 0xC0220020
	STATUS_FWP_INVALID_INTERVAL                                        NtStatus = 0xC0220021
	STATUS_FWP_ZERO_LENGTH_ARRAY                                       NtStatus = 0xC0220022
	STATUS_FWP_NULL_DISPLAY_NAME                                       NtStatus = 0xC0220023
	STATUS_FWP_INVALID_ACTION_TYPE                                     NtStatus = 0xC0220024
	STATUS_FWP_INVALID_WEIGHT                                          NtStatus = 0xC0220025
	STATUS_FWP_MATCH_TYPE_MISMATCH                                     NtStatus = 0xC0220026
	STATUS_FWP_TYPE_MISMATCH                                           NtStatus = 0xC0220027
	STATUS_FWP_OUT_OF_BOUNDS                                           NtStatus = 0xC0220028
	STATUS_FWP_RESERVED                                                NtStatus = 0xC0220029
	STATUS_FWP_DUPLICATE_CONDITION                                     NtStatus = 0xC022002A
	STATUS_FWP_DUPLICATE_KEYMOD                                        NtStatus = 0xC022002B
	STATUS_FWP_ACTION_INCOMPATIBLE_WITH_LAYER                          NtStatus = 0xC022002C
	STATUS_FWP_ACTION_INCOMPATIBLE_WITH_SUBLAYER                       NtStatus = 0xC022002D
	STATUS_FWP_CONTEXT_INCOMPATIBLE_WITH_LAYER                         NtStatus = 0xC022002E
	STATUS_FWP_CONTEXT_INCOMPATIBLE_WITH_CALLOUT                       NtStatus = 0xC022002F
	STATUS_FWP_INCOMPATIBLE_AUTH_METHOD                                NtStatus = 0xC0220030
	STATUS_FWP_INCOMPATIBLE_DH_GROUP                                   NtStatus = 0xC0220031
	STATUS_FWP_EM_NOT_SUPPORTED                                        NtStatus = 0xC0220032
	STATUS_FWP_NEVER_MATCH                                             NtStatus = 0xC0220033
	STATUS_FWP_PROVIDER_CONTEXT_MISMATCH                               NtStatus = 0xC0220034
	STATUS_FWP_INVALID_PARAMETER                                       NtStatus = 0xC0220035
	STATUS_FWP_TOO_MANY_SUBLAYERS                                      NtStatus = 0xC0220036
	STATUS_FWP_CALLOUT_NOTIFICATION_FAILED                             NtStatus = 0xC0220037
	STATUS_FWP_INCOMPATIBLE_AUTH_CONFIG                                NtStatus = 0xC0220038
	STATUS_FWP_INCOMPATIBLE_CIPHER_CONFIG                              NtStatus = 0xC0220039
	STATUS_FWP_DUPLICATE_AUTH_METHOD                                   NtStatus = 0xC022003C
	STATUS_FWP_TCPIP_NOT_READY                                         NtStatus = 0xC0220100
	STATUS_FWP_INJECT_HANDLE_CLOSING                                   NtStatus = 0xC0220101
	STATUS_FWP_INJECT_HANDLE_STALE                                     NtStatus = 0xC0220102
	STATUS_FWP_CANNOT_PEND                                             NtStatus = 0xC0220103
	STATUS_NDIS_CLOSING                                                NtStatus = 0xC0230002
	STATUS_NDIS_BAD_VERSION                                            NtStatus = 0xC0230004
	STATUS_NDIS_BAD_CHARACTERISTICS                                    NtStatus = 0xC0230005
	STATUS_NDIS_ADAPTER_NOT_FOUND                                      NtStatus = 0xC0230006
	STATUS_NDIS_OPEN_FAILED                                            NtStatus = 0xC0230007
	STATUS_NDIS_DEVICE_FAILED                                          NtStatus = 0xC0230008
	STATUS_NDIS_MULTICAST_FULL                                         NtStatus = 0xC0230009
	STATUS_NDIS_MULTICAST_EXISTS                                       NtStatus = 0xC023000A
	STATUS_NDIS_MULTICAST_NOT_FOUND                                    NtStatus = 0xC023000B
	STATUS_NDIS_REQUEST_ABORTED                                        NtStatus = 0xC023000C
	STATUS_NDIS_RESET_IN_PROGRESS                                      NtStatus = 0xC023000D
	STATUS_NDIS_INVALID_PACKET                                         NtStatus = 0xC023000F
	STATUS_NDIS_INVALID_DEVICE_REQUEST                                 NtStatus = 0xC0230010
	STATUS_NDIS_ADAPTER_NOT_READY                                      NtStatus = 0xC0230011
	STATUS_NDIS_INVALID_LENGTH                                         NtStatus = 0xC0230014
	STATUS_NDIS_INVALID_DATA                                           NtStatus = 0xC0230015
	STATUS_NDIS_BUFFER_TOO_SHORT                                       NtStatus = 0xC0230016
	STATUS_NDIS_INVALID_OID                                            NtStatus = 0xC0230017
	STATUS_NDIS_ADAPTER_REMOVED                                        NtStatus = 0xC0230018
	STATUS_NDIS_UNSUPPORTED_MEDIA                                      NtStatus = 0xC0230019
	STATUS_NDIS_GROUP_ADDRESS_IN_USE                                   NtStatus = 0xC023001A
	STATUS_NDIS_FILE_NOT_FOUND                                         NtStatus = 0xC023001B
	STATUS_NDIS_ERROR_READING_FILE                                     NtStatus = 0xC023001C
	STATUS_NDIS_ALREADY_MAPPED                                         NtStatus = 0xC023001D
	STATUS_NDIS_RESOURCE_CONFLICT                                      NtStatus = 0xC023001E
	STATUS_NDIS_MEDIA_DISCONNECTED                                     NtStatus = 0xC023001F
	STATUS_NDIS_INVALID_ADDRESS                                        NtStatus = 0xC0230022
	STATUS_NDIS_PAUSED                                                 NtStatus = 0xC023002A
	STATUS_NDIS_INTERFACE_NOT_FOUND                                    NtStatus = 0xC023002B
	STATUS_NDIS_UNSUPPORTED_REVISION                                   NtStatus = 0xC023002C
	STATUS_NDIS_INVALID_PORT                                           NtStatus = 0xC023002D
	STATUS_NDIS_INVALID_PORT_STATE                                     NtStatus = 0xC023002E
	STATUS_NDIS_LOW_POWER_STATE                                        NtStatus = 0xC023002F
	STATUS_NDIS_NOT_SUPPORTED                                          NtStatus = 0xC02300BB
	STATUS_NDIS_OFFLOAD_POLICY                                         NtStatus = 0xC023100F
	STATUS_NDIS_OFFLOAD_CONNECTION_REJECTED                            NtStatus = 0xC0231012
	STATUS_NDIS_OFFLOAD_PATH_REJECTED                                  NtStatus = 0xC0231013
	STATUS_NDIS_DOT11_AUTO_CONFIG_ENABLED                              NtStatus = 0xC0232000
	STATUS_NDIS_DOT11_MEDIA_IN_USE                                     NtStatus = 0xC0232001
	STATUS_NDIS_DOT11_POWER_STATE_INVALID                              NtStatus = 0xC0232002
	STATUS_NDIS_PM_WOL_PATTERN_LIST_FULL                               NtStatus = 0xC0232003
	STATUS_NDIS_PM_PROTOCOL_OFFLOAD_LIST_FULL                          NtStatus = 0xC0232004
	STATUS_IPSEC_BAD_SPI                                               NtStatus = 0xC0360001
	STATUS_IPSEC_SA_LIFETIME_EXPIRED                                   NtStatus = 0xC0360002
	STATUS_IPSEC_WRONG_SA                                              NtStatus = 0xC0360003
	STATUS_IPSEC_REPLAY_CHECK_FAILED                                   NtStatus = 0xC0360004
	STATUS_IPSEC_INVALID_PACKET                                        NtStatus = 0xC0360005
	STATUS_IPSEC_INTEGRITY_CHECK_FAILED                                NtStatus = 0xC0360006
	STATUS_IPSEC_CLEAR_TEXT_DROP                                       NtStatus = 0xC0360007
	STATUS_IPSEC_AUTH_FIREWALL_DROP                                    NtStatus = 0xC0360008
	STATUS_IPSEC_THROTTLE_DROP                                         NtStatus = 0xC0360009
	STATUS_IPSEC_DOSP_BLOCK                                            NtStatus = 0xC0368000
	STATUS_IPSEC_DOSP_RECEIVED_MULTICAST                               NtStatus = 0xC0368001
	STATUS_IPSEC_DOSP_INVALID_PACKET                                   NtStatus = 0xC0368002
	STATUS_IPSEC_DOSP_STATE_LOOKUP_FAILED                              NtStatus = 0xC0368003
	STATUS_IPSEC_DOSP_MAX_ENTRIES                                      NtStatus = 0xC0368004
	STATUS_IPSEC_DOSP_KEYMOD_NOT_ALLOWED                               NtStatus = 0xC0368005
	STATUS_IPSEC_DOSP_MAX_PER_IP_RATELIMIT_QUEUES                      NtStatus = 0xC0368006
	STATUS_VOLMGR_MIRROR_NOT_SUPPORTED                                 NtStatus = 0xC038005B
	STATUS_VOLMGR_RAID5_NOT_SUPPORTED                                  NtStatus = 0xC038005C
	STATUS_VIRTDISK_PROVIDER_NOT_FOUND                                 NtStatus = 0xC03A0014
	STATUS_VIRTDISK_NOT_VIRTUAL_DISK                                   NtStatus = 0xC03A0015
	STATUS_VHD_PARENT_VHD_ACCESS_DENIED                                NtStatus = 0xC03A0016
	STATUS_VHD_CHILD_PARENT_SIZE_MISMATCH                              NtStatus = 0xC03A0017
	STATUS_VHD_DIFFERENCING_CHAIN_CYCLE_DETECTED                       NtStatus = 0xC03A0018
	STATUS_VHD_DIFFERENCING_CHAIN_ERROR_IN_PARENT                      NtStatus = 0xC03A0019
)

func text(e NtStatus) string {
	switch e {
	case STATUS_SUCCESS:
		return "The operation completed successfully. "
	case STATUS_WAIT_1:
		return "The caller specified WaitAny for WaitType and one of the dispatcher objects in the Object array has been set to the signaled state."
	case STATUS_WAIT_2:
		return "The caller specified WaitAny for WaitType and one of the dispatcher objects in the Object array has been set to the signaled state."
	case STATUS_WAIT_3:
		return "The caller specified WaitAny for WaitType and one of the dispatcher objects in the Object array has been set to the signaled state."
	case STATUS_WAIT_63:
		return "The caller specified WaitAny for WaitType and one of the dispatcher objects in the Object array has been set to the signaled state."
	case STATUS_ABANDONED:
		return "The caller attempted to wait for a mutex that has been abandoned."
	case STATUS_ABANDONED_WAIT_63:
		return "The caller attempted to wait for a mutex that has been abandoned."
	case STATUS_USER_APC:
		return "A user-mode APC was delivered before the given Interval expired."
	case STATUS_ALERTED:
		return "The delay completed because the thread was alerted."
	case STATUS_TIMEOUT:
		return "The given Timeout interval expired."
	case STATUS_PENDING:
		return "The operation that was requested is pending completion."
	case STATUS_REPARSE:
		return "A reparse should be performed by the Object Manager because the name of the file resulted in a symbolic link."
	case STATUS_MORE_ENTRIES:
		return "Returned by enumeration APIs to indicate more information is available to successive calls."
	case STATUS_NOT_ALL_ASSIGNED:
		return "Indicates not all privileges or groups that are referenced are assigned to the caller. This allows, for example, all privileges to be disabled without having to know exactly which privileges are assigned."
	case STATUS_SOME_NOT_MAPPED:
		return "Some of the information to be translated has not been translated."
	case STATUS_OPLOCK_BREAK_IN_PROGRESS:
		return "An open/create operation completed while an opportunistic lock (oplock) break is underway."
	case STATUS_VOLUME_MOUNTED:
		return "A new volume has been mounted by a file system."
	case STATUS_RXACT_COMMITTED:
		return "This success level status indicates that the transaction state already exists for the registry subtree but that a transaction commit was previously aborted. The commit has now been completed."
	case STATUS_NOTIFY_CLEANUP:
		return "Indicates that a notify change request has been completed due to closing the handle that made the notify change request."
	case STATUS_NOTIFY_ENUM_DIR:
		return "Indicates that a notify change request is being completed and that the information is not being returned in the caller's buffer. The caller now needs to enumerate the files to find the changes."
	case STATUS_NO_QUOTAS_FOR_ACCOUNT:
		return "{No Quotas} No system quota limits are specifically set for this account."
	case STATUS_PRIMARY_TRANSPORT_CONNECT_FAILED:
		return "{Connect Failure on Primary Transport} An attempt was made to connect to the remote server %hs on the primary transport, but the connection failed. The computer WAS able to connect on a secondary transport."
	case STATUS_PAGE_FAULT_TRANSITION:
		return "The page fault was a transition fault."
	case STATUS_PAGE_FAULT_DEMAND_ZERO:
		return "The page fault was a demand zero fault."
	case STATUS_PAGE_FAULT_COPY_ON_WRITE:
		return "The page fault was a demand zero fault."
	case STATUS_PAGE_FAULT_GUARD_PAGE:
		return "The page fault was a demand zero fault."
	case STATUS_PAGE_FAULT_PAGING_FILE:
		return "The page fault was satisfied by reading from a secondary storage device."
	case STATUS_CACHE_PAGE_LOCKED:
		return "The cached page was locked during operation."
	case STATUS_CRASH_DUMP:
		return "The crash dump exists in a paging file."
	case STATUS_BUFFER_ALL_ZEROS:
		return "The specified buffer contains all zeros."
	case STATUS_REPARSE_OBJECT:
		return "A reparse should be performed by the Object Manager because the name of the file resulted in a symbolic link."
	case STATUS_RESOURCE_REQUIREMENTS_CHANGED:
		return "The device has succeeded a query-stop and its resource requirements have changed."
	case STATUS_TRANSLATION_COMPLETE:
		return "The translator has translated these resources into the global space and no additional translations should be performed."
	case STATUS_DS_MEMBERSHIP_EVALUATED_LOCALLY:
		return "The directory service evaluated group memberships locally, because it was unable to contact a global catalog server."
	case STATUS_NOTHING_TO_TERMINATE:
		return "A process being terminated has no threads to terminate."
	case STATUS_PROCESS_NOT_IN_JOB:
		return "The specified process is not part of a job."
	case STATUS_PROCESS_IN_JOB:
		return "The specified process is part of a job."
	case STATUS_VOLSNAP_HIBERNATE_READY:
		return "{Volume Shadow Copy Service} The system is now ready for hibernation."
	case STATUS_FSFILTER_OP_COMPLETED_SUCCESSFULLY:
		return "A file system or file system filter driver has successfully completed an FsFilter operation."
	case STATUS_INTERRUPT_VECTOR_ALREADY_CONNECTED:
		return "The specified interrupt vector was already connected."
	case STATUS_INTERRUPT_STILL_CONNECTED:
		return "The specified interrupt vector is still connected."
	case STATUS_PROCESS_CLONED:
		return "The current process is a cloned process."
	case STATUS_FILE_LOCKED_WITH_ONLY_READERS:
		return "The file was locked and all users of the file can only read."
	case STATUS_FILE_LOCKED_WITH_WRITERS:
		return "The file was locked and at least one user of the file can write."
	case STATUS_RESOURCEMANAGER_READ_ONLY:
		return "The specified ResourceManager made no changes or updates to the resource under this transaction."
	case STATUS_WAIT_FOR_OPLOCK:
		return "An operation is blocked and waiting for an oplock."
	case DBG_EXCEPTION_HANDLED:
		return "Debugger handled the exception."
	case DBG_CONTINUE:
		return "The debugger continued."
	case STATUS_FLT_IO_COMPLETE:
		return "The IO was completed by a filter."
	case STATUS_FILE_NOT_AVAILABLE:
		return "The file is temporarily unavailable."
	case STATUS_CALLBACK_RETURNED_THREAD_AFFINITY:
		return "A threadpool worker thread entered a callback at thread affinity %p and exited at affinity %p.This is unexpected, indicating that the callback missed restoring the priority."
	case STATUS_OBJECT_NAME_EXISTS:
		return "{Object Exists} An attempt was made to create an object but the object name already exists."
	case STATUS_THREAD_WAS_SUSPENDED:
		return "{Thread Suspended} A thread termination occurred while the thread was suspended. The thread resumed, and termination proceeded."
	case STATUS_WORKING_SET_LIMIT_RANGE:
		return "{Working Set Range Error} An attempt was made to set the working set minimum or maximum to values that are outside the allowable range."
	case STATUS_IMAGE_NOT_AT_BASE:
		return "{Image Relocated} An image file could not be mapped at the address that is specified in the image file. Local fixes must be performed on this image."
	case STATUS_RXACT_STATE_CREATED:
		return "This informational level status indicates that a specified registry subtree transaction state did not yet exist and had to be created."
	case STATUS_SEGMENT_NOTIFICATION:
		return "{Segment Load} A virtual DOS machine (VDM) is loading, unloading, or moving an MS-DOS or Win16 program segment image. An exception is raised so that a debugger can load, unload, or track symbols and breakpoints within these 16-bit segments."
	case STATUS_LOCAL_USER_SESSION_KEY:
		return "{Local Session Key} A user session key was requested for a local remote procedure call (RPC) connection. The session key that is returned is a constant value and not unique to this connection."
	case STATUS_BAD_CURRENT_DIRECTORY:
		return "{Invalid Current Directory} The process cannot switch to the startup current directory %hs. Select OK to set the current directory to %hs, or select CANCEL to exit."
	case STATUS_SERIAL_MORE_WRITES:
		return "{Serial IOCTL Complete} A serial I/O operation was completed by another write to a serial port. (The IOCTL_SERIAL_XOFF_COUNTER reached zero.)"
	case STATUS_REGISTRY_RECOVERED:
		return "{Registry Recovery} One of the files that contains the system registry data had to be recovered by using a log or alternate copy. The recovery was successful."
	case STATUS_FT_READ_RECOVERY_FROM_BACKUP:
		return "{Redundant Read} To satisfy a read request, the Windows NT operating system fault-tolerant file system successfully read the requested data from a redundant copy. This was done because the file system encountered a failure on a member of the fault-tolerant volume but was unable to reassign the failing area of the device."
	case STATUS_FT_WRITE_RECOVERY:
		return "{Redundant Write} To satisfy a write request, the Windows NT fault-tolerant file system successfully wrote a redundant copy of the information. This was done because the file system encountered a failure on a member of the fault-tolerant volume but was unable to reassign the failing area of the device."
	case STATUS_SERIAL_COUNTER_TIMEOUT:
		return "{Serial IOCTL Timeout} A serial I/O operation completed because the time-out period expired. (The IOCTL_SERIAL_XOFF_COUNTER had not reached zero.)"
	case STATUS_NULL_LM_PASSWORD:
		return "{Password Too Complex} The Windows password is too complex to be converted to a LAN Manager password. The LAN Manager password that returned is a NULL string."
	case STATUS_IMAGE_MACHINE_TYPE_MISMATCH:
		return "{Machine Type Mismatch} The image file %hs is valid but is for a machine type other than the current machine. Select OK to continue, or CANCEL to fail the DLL load."
	case STATUS_RECEIVE_PARTIAL:
		return "{Partial Data Received} The network transport returned partial data to its client. The remaining data will be sent later."
	case STATUS_RECEIVE_EXPEDITED:
		return "{Expedited Data Received} The network transport returned data to its client that was marked as expedited by the remote system."
	case STATUS_RECEIVE_PARTIAL_EXPEDITED:
		return "{Partial Expedited Data Received} The network transport returned partial data to its client and this data was marked as expedited by the remote system. The remaining data will be sent later."
	case STATUS_EVENT_DONE:
		return "{TDI Event Done} The TDI indication has completed successfully."
	case STATUS_EVENT_PENDING:
		return "{TDI Event Pending} The TDI indication has entered the pending state."
	case STATUS_CHECKING_FILE_SYSTEM:
		return "Checking file system on %wZ."
	case STATUS_FATAL_APP_EXIT:
		return "{Fatal Application Exit} %hs"
	case STATUS_PREDEFINED_HANDLE:
		return "The specified registry key is referenced by a predefined handle."
	case STATUS_WAS_UNLOCKED:
		return "{Page Unlocked} The page protection of a locked page was changed to 'No Access' and the page was unlocked from memory and from the process."
	case STATUS_SERVICE_NOTIFICATION:
		return "%hs"
	case STATUS_WAS_LOCKED:
		return "{Page Locked} One of the pages to lock was already locked."
	case STATUS_LOG_HARD_ERROR:
		return "Application popup: %1 : %2"
	case STATUS_ALREADY_WIN32:
		return "A Win32 process already exists."
	case STATUS_WX86_UNSIMULATE:
		return "An exception status code that is used by the Win32 x86 emulation subsystem."
	case STATUS_WX86_CONTINUE:
		return "An exception status code that is used by the Win32 x86 emulation subsystem."
	case STATUS_WX86_SINGLE_STEP:
		return "An exception status code that is used by the Win32 x86 emulation subsystem."
	case STATUS_WX86_BREAKPOINT:
		return "An exception status code that is used by the Win32 x86 emulation subsystem."
	case STATUS_WX86_EXCEPTION_CONTINUE:
		return "An exception status code that is used by the Win32 x86 emulation subsystem."
	case STATUS_WX86_EXCEPTION_LASTCHANCE:
		return "An exception status code that is used by the Win32 x86 emulation subsystem."
	case STATUS_WX86_EXCEPTION_CHAIN:
		return "An exception status code that is used by the Win32 x86 emulation subsystem."
	case STATUS_IMAGE_MACHINE_TYPE_MISMATCH_EXE:
		return "{Machine Type Mismatch} The image file %hs is valid but is for a machine type other than the current machine."
	case STATUS_NO_YIELD_PERFORMED:
		return "A yield execution was performed and no thread was available to run."
	case STATUS_TIMER_RESUME_IGNORED:
		return "The resume flag to a timer API was ignored."
	case STATUS_ARBITRATION_UNHANDLED:
		return "The arbiter has deferred arbitration of these resources to its parent."
	case STATUS_CARDBUS_NOT_SUPPORTED:
		return "The device has detected a CardBus card in its slot."
	case STATUS_WX86_CREATEWX86TIB:
		return "An exception status code that is used by the Win32 x86 emulation subsystem."
	case STATUS_MP_PROCESSOR_MISMATCH:
		return "The CPUs in this multiprocessor system are not all the same revision level. To use all processors, the operating system restricts itself to the features of the least capable processor in the system. If problems occur with this system, contact the CPU manufacturer to see if this mix of processors is supported."
	case STATUS_HIBERNATED:
		return "The system was put into hibernation."
	case STATUS_RESUME_HIBERNATION:
		return "The system was resumed from hibernation."
	case STATUS_FIRMWARE_UPDATED:
		return "Windows has detected that the system firmware (BIOS) was updated [previous firmware date = %2, current firmware date %3]."
	case STATUS_DRIVERS_LEAKING_LOCKED_PAGES:
		return "A device driver is leaking locked I/O pages and is causing system degradation. The system has automatically enabled the tracking code to try and catch the culprit."
	case STATUS_MESSAGE_RETRIEVED:
		return "The ALPC message being canceled has already been retrieved from the queue on the other side."
	case STATUS_SYSTEM_POWERSTATE_TRANSITION:
		return "The system power state is transitioning from %2 to %3."
	case STATUS_ALPC_CHECK_COMPLETION_LIST:
		return "The receive operation was successful. Check the ALPC completion list for the received message."
	case STATUS_SYSTEM_POWERSTATE_COMPLEX_TRANSITION:
		return "The system power state is transitioning from %2 to %3 but could enter %4."
	case STATUS_ACCESS_AUDIT_BY_POLICY:
		return "Access to %1 is monitored by policy rule %2."
	case STATUS_ABANDON_HIBERFILE:
		return "A valid hibernation file has been invalidated and should be abandoned."
	case STATUS_BIZRULES_NOT_ENABLED:
		return "Business rule scripts are disabled for the calling application."
	case STATUS_WAKE_SYSTEM:
		return "The system has awoken."
	case STATUS_DS_SHUTTING_DOWN:
		return "The directory service is shutting down."
	case DBG_REPLY_LATER:
		return "Debugger will reply later."
	case DBG_UNABLE_TO_PROVIDE_HANDLE:
		return "Debugger cannot provide a handle."
	case DBG_TERMINATE_THREAD:
		return "Debugger terminated the thread."
	case DBG_TERMINATE_PROCESS:
		return "Debugger terminated the process."
	case DBG_CONTROL_C:
		return "Debugger obtained control of C."
	case DBG_PRINTEXCEPTION_C:
		return "Debugger printed an exception on control C."
	case DBG_RIPEXCEPTION:
		return "Debugger received a RIP exception."
	case DBG_CONTROL_BREAK:
		return "Debugger received a control break."
	case DBG_COMMAND_EXCEPTION:
		return "Debugger command communication exception."
	case RPC_NT_UUID_LOCAL_ONLY:
		return "A UUID that is valid only on this computer has been allocated."
	case RPC_NT_SEND_INCOMPLETE:
		return "Some data remains to be sent in the request buffer."
	case STATUS_CTX_CDM_CONNECT:
		return "The Client Drive Mapping Service has connected on Terminal Connection."
	case STATUS_CTX_CDM_DISCONNECT:
		return "The Client Drive Mapping Service has disconnected on Terminal Connection."
	case STATUS_SXS_RELEASE_ACTIVATION_CONTEXT:
		return "A kernel mode component is releasing a reference on an activation context."
	case STATUS_RECOVERY_NOT_NEEDED:
		return "The transactional resource manager is already consistent. Recovery is not needed."
	case STATUS_RM_ALREADY_STARTED:
		return "The transactional resource manager has already been started."
	case STATUS_LOG_NO_RESTART:
		return "The log service encountered a log stream with no restart area."
	case STATUS_VIDEO_DRIVER_DEBUG_REPORT_REQUEST:
		return "{Display Driver Recovered From Failure} The %hs display driver has detected a failure and recovered from it. Some graphical operations may have failed. The next time you restart the machine, a dialog box appears, giving you an opportunity to upload data about this failure to Microsoft."
	case STATUS_GRAPHICS_PARTIAL_DATA_POPULATED:
		return "The specified buffer is not big enough to contain the entire requested dataset. Partial data is populated up to the size of the buffer.The caller needs to provide a buffer of the size as specified in the partially populated buffer's content (interface specific)."
	case STATUS_GRAPHICS_DRIVER_MISMATCH:
		return "The kernel driver detected a version mismatch between it and the user mode driver."
	case STATUS_GRAPHICS_MODE_NOT_PINNED:
		return "No mode is pinned on the specified VidPN source/target."
	case STATUS_GRAPHICS_NO_PREFERRED_MODE:
		return "The specified mode set does not specify a preference for one of its modes."
	case STATUS_GRAPHICS_DATASET_IS_EMPTY:
		return "The specified dataset (for example, mode set, frequency range set, descriptor set, or topology) is empty."
	case STATUS_GRAPHICS_NO_MORE_ELEMENTS_IN_DATASET:
		return "The specified dataset (for example, mode set, frequency range set, descriptor set, or topology) does not contain any more elements."
	case STATUS_GRAPHICS_PATH_CONTENT_GEOMETRY_TRANSFORMATION_NOT_PINNED:
		return "The specified content transformation is not pinned on the specified VidPN present path."
	case STATUS_GRAPHICS_UNKNOWN_CHILD_STATUS:
		return "The child device presence was not reliably detected."
	case STATUS_GRAPHICS_LEADLINK_START_DEFERRED:
		return "Starting the lead adapter in a linked configuration has been temporarily deferred."
	case STATUS_GRAPHICS_POLLING_TOO_FREQUENTLY:
		return "The display adapter is being polled for children too frequently at the same polling level."
	case STATUS_GRAPHICS_START_DEFERRED:
		return "Starting the adapter has been temporarily deferred."
	case STATUS_NDIS_INDICATION_REQUIRED:
		return "The request will be completed later by an NDIS status indication."
	case STATUS_GUARD_PAGE_VIOLATION:
		return "{EXCEPTION} Guard Page Exception A page of memory that marks the end of a data structure, such as a stack or an array, has been accessed."
	case STATUS_DATATYPE_MISALIGNMENT:
		return "{EXCEPTION} Alignment Fault A data type misalignment was detected in a load or store instruction."
	case STATUS_BREAKPOINT:
		return "{EXCEPTION} Breakpoint A breakpoint has been reached."
	case STATUS_SINGLE_STEP:
		return "{EXCEPTION} Single Step A single step or trace operation has just been completed."
	case STATUS_BUFFER_OVERFLOW:
		return "{Buffer Overflow} The data was too large to fit into the specified buffer."
	case STATUS_NO_MORE_FILES:
		return "{No More Files} No more files were found which match the file specification."
	case STATUS_WAKE_SYSTEM_DEBUGGER:
		return "{Kernel Debugger Awakened} The system debugger was awakened by an interrupt."
	case STATUS_HANDLES_CLOSED:
		return "{Handles Closed} Handles to objects have been automatically closed because of the requested operation."
	case STATUS_NO_INHERITANCE:
		return "{Non-Inheritable ACL} An access control list (ACL) contains no components that can be inherited."
	case STATUS_GUID_SUBSTITUTION_MADE:
		return "{GUID Substitution} During the translation of a globally unique identifier (GUID) to a Windows security ID (SID), no administratively defined GUID prefix was found. A substitute prefix was used, which will not compromise system security. However, this may provide a more restrictive access than intended."
	case STATUS_PARTIAL_COPY:
		return "Because of protection conflicts, not all the requested bytes could be copied."
	case STATUS_DEVICE_PAPER_EMPTY:
		return "{Out of Paper} The printer is out of paper."
	case STATUS_DEVICE_POWERED_OFF:
		return "{Device Power Is Off} The printer power has been turned off."
	case STATUS_DEVICE_OFF_LINE:
		return "{Device Offline} The printer has been taken offline."
	case STATUS_DEVICE_BUSY:
		return "{Device Busy} The device is currently busy."
	case STATUS_NO_MORE_EAS:
		return "{No More EAs} No more extended attributes (EAs) were found for the file."
	case STATUS_INVALID_EA_NAME:
		return "{Illegal EA} The specified extended attribute (EA) name contains at least one illegal character."
	case STATUS_EA_LIST_INCONSISTENT:
		return "{Inconsistent EA List} The extended attribute (EA) list is inconsistent."
	case STATUS_INVALID_EA_FLAG:
		return "{Invalid EA Flag} An invalid extended attribute (EA) flag was set."
	case STATUS_VERIFY_REQUIRED:
		return "{Verifying Disk} The media has changed and a verify operation is in progress; therefore, no reads or writes may be performed to the device, except those that are used in the verify operation."
	case STATUS_EXTRANEOUS_INFORMATION:
		return "{Too Much Information} The specified access control list (ACL) contained more information than was expected."
	case STATUS_RXACT_COMMIT_NECESSARY:
		return "This warning level status indicates that the transaction state already exists for the registry subtree, but that a transaction commit was previously aborted. The commit has NOT been completed but has not been rolled back either; therefore, it may still be committed, if needed."
	case STATUS_NO_MORE_ENTRIES:
		return "{No More Entries} No more entries are available from an enumeration operation."
	case STATUS_FILEMARK_DETECTED:
		return "{Filemark Found} A filemark was detected."
	case STATUS_MEDIA_CHANGED:
		return "{Media Changed} The media may have changed."
	case STATUS_BUS_RESET:
		return "{I/O Bus Reset} An I/O bus reset was detected."
	case STATUS_END_OF_MEDIA:
		return "{End of Media} The end of the media was encountered."
	case STATUS_BEGINNING_OF_MEDIA:
		return "The beginning of a tape or partition has been detected."
	case STATUS_MEDIA_CHECK:
		return "{Media Changed} The media may have changed."
	case STATUS_SETMARK_DETECTED:
		return "A tape access reached a set mark."
	case STATUS_NO_DATA_DETECTED:
		return "During a tape access, the end of the data written is reached."
	case STATUS_REDIRECTOR_HAS_OPEN_HANDLES:
		return "The redirector is in use and cannot be unloaded."
	case STATUS_SERVER_HAS_OPEN_HANDLES:
		return "The server is in use and cannot be unloaded."
	case STATUS_ALREADY_DISCONNECTED:
		return "The specified connection has already been disconnected."
	case STATUS_LONGJUMP:
		return "A long jump has been executed."
	case STATUS_CLEANER_CARTRIDGE_INSTALLED:
		return "A cleaner cartridge is present in the tape library."
	case STATUS_PLUGPLAY_QUERY_VETOED:
		return "The Plug and Play query operation was not successful."
	case STATUS_UNWIND_CONSOLIDATE:
		return "A frame consolidation has been executed."
	case STATUS_REGISTRY_HIVE_RECOVERED:
		return "{Registry Hive Recovered} The registry hive (file): %hs was corrupted and it has been recovered. Some data might have been lost."
	case STATUS_DLL_MIGHT_BE_INSECURE:
		return "The application is attempting to run executable code from the module %hs. This may be insecure. An alternative, %hs, is available. Should the application use the secure module %hs?"
	case STATUS_DLL_MIGHT_BE_INCOMPATIBLE:
		return "The application is loading executable code from the module %hs. This is secure but may be incompatible with previous releases of the operating system. An alternative, %hs, is available. Should the application use the secure module %hs?"
	case STATUS_STOPPED_ON_SYMLINK:
		return "The create operation stopped after reaching a symbolic link."
	case STATUS_DEVICE_REQUIRES_CLEANING:
		return "The device has indicated that cleaning is necessary."
	case STATUS_DEVICE_DOOR_OPEN:
		return "The device has indicated that its door is open. Further operations require it closed and secured."
	case STATUS_DATA_LOST_REPAIR:
		return "Windows discovered a corruption in the file %hs. This file has now been repaired. Check if any data in the file was lost because of the corruption."
	case DBG_EXCEPTION_NOT_HANDLED:
		return "Debugger did not handle the exception."
	case STATUS_CLUSTER_NODE_ALREADY_UP:
		return "The cluster node is already up."
	case STATUS_CLUSTER_NODE_ALREADY_DOWN:
		return "The cluster node is already down."
	case STATUS_CLUSTER_NETWORK_ALREADY_ONLINE:
		return "The cluster network is already online."
	case STATUS_CLUSTER_NETWORK_ALREADY_OFFLINE:
		return "The cluster network is already offline."
	case STATUS_CLUSTER_NODE_ALREADY_MEMBER:
		return "The cluster node is already a member of the cluster."
	case STATUS_COULD_NOT_RESIZE_LOG:
		return "The log could not be set to the requested size."
	case STATUS_NO_TXF_METADATA:
		return "There is no transaction metadata on the file."
	case STATUS_CANT_RECOVER_WITH_HANDLE_OPEN:
		return "The file cannot be recovered because there is a handle still open on it."
	case STATUS_TXF_METADATA_ALREADY_PRESENT:
		return "Transaction metadata is already present on this file and cannot be superseded."
	case STATUS_TRANSACTION_SCOPE_CALLBACKS_NOT_SET:
		return "A transaction scope could not be entered because the scope handler has not been initialized."
	case STATUS_VIDEO_HUNG_DISPLAY_DRIVER_THREAD_RECOVERED:
		return "{Display Driver Stopped Responding and recovered} The %hs display driver has stopped working normally. The recovery had been performed."
	case STATUS_FLT_BUFFER_TOO_SMALL:
		return "{Buffer too small} The buffer is too small to contain the entry. No information has been written to the buffer."
	case STATUS_FVE_PARTIAL_METADATA:
		return "Volume metadata read or write is incomplete."
	case STATUS_FVE_TRANSIENT_STATE:
		return "BitLocker encryption keys were ignored because the volume was in a transient state."
	case STATUS_UNSUCCESSFUL:
		return "{Operation Failed} The requested operation was unsuccessful."
	case STATUS_NOT_IMPLEMENTED:
		return "{Not Implemented} The requested operation is not implemented."
	case STATUS_INVALID_INFO_CLASS:
		return "{Invalid Parameter} The specified information class is not a valid information class for the specified object."
	case STATUS_INFO_LENGTH_MISMATCH:
		return "The specified information record length does not match the length that is required for the specified information class."
	case STATUS_ACCESS_VIOLATION:
		return "The instruction at 0x%08lx referenced memory at 0x%08lx. The memory could not be %s."
	case STATUS_IN_PAGE_ERROR:
		return "The instruction at 0x%08lx referenced memory at 0x%08lx. The required data was not placed into memory because of an I/O error status of 0x%08lx."
	case STATUS_PAGEFILE_QUOTA:
		return "The page file quota for the process has been exhausted."
	case STATUS_INVALID_HANDLE:
		return "An invalid HANDLE was specified."
	case STATUS_BAD_INITIAL_STACK:
		return "An invalid initial stack was specified in a call to NtCreateThread."
	case STATUS_BAD_INITIAL_PC:
		return "An invalid initial start address was specified in a call to NtCreateThread."
	case STATUS_INVALID_CID:
		return "An invalid client ID was specified."
	case STATUS_TIMER_NOT_CANCELED:
		return "An attempt was made to cancel or set a timer that has an associated APC and the specified thread is not the thread that originally set the timer with an associated APC routine."
	case STATUS_INVALID_PARAMETER:
		return "An invalid parameter was passed to a service or function."
	case STATUS_NO_SUCH_DEVICE:
		return "A device that does not exist was specified."
	case STATUS_NO_SUCH_FILE:
		return "{File Not Found} The file %hs does not exist."
	case STATUS_INVALID_DEVICE_REQUEST:
		return "The specified request is not a valid operation for the target device."
	case STATUS_END_OF_FILE:
		return "The end-of-file marker has been reached. There is no valid data in the file beyond this marker."
	case STATUS_WRONG_VOLUME:
		return "{Wrong Volume} The wrong volume is in the drive. Insert volume %hs into drive %hs."
	case STATUS_NO_MEDIA_IN_DEVICE:
		return "{No Disk} There is no disk in the drive. Insert a disk into drive %hs."
	case STATUS_UNRECOGNIZED_MEDIA:
		return "{Unknown Disk Format} The disk in drive %hs is not formatted properly. Check the disk, and reformat it, if needed."
	case STATUS_NONEXISTENT_SECTOR:
		return "{Sector Not Found} The specified sector does not exist."
	case STATUS_MORE_PROCESSING_REQUIRED:
		return "{Still Busy} The specified I/O request packet (IRP) cannot be disposed of because the I/O operation is not complete."
	case STATUS_NO_MEMORY:
		return "{Not Enough Quota} Not enough virtual memory or paging file quota is available to complete the specified operation."
	case STATUS_CONFLICTING_ADDRESSES:
		return "{Conflicting Address Range} The specified address range conflicts with the address space."
	case STATUS_NOT_MAPPED_VIEW:
		return "The address range to unmap is not a mapped view."
	case STATUS_UNABLE_TO_FREE_VM:
		return "The virtual memory cannot be freed."
	case STATUS_UNABLE_TO_DELETE_SECTION:
		return "The specified section cannot be deleted."
	case STATUS_INVALID_SYSTEM_SERVICE:
		return "An invalid system service was specified in a system service call."
	case STATUS_ILLEGAL_INSTRUCTION:
		return "{EXCEPTION} Illegal Instruction An attempt was made to execute an illegal instruction."
	case STATUS_INVALID_LOCK_SEQUENCE:
		return "{Invalid Lock Sequence} An attempt was made to execute an invalid lock sequence."
	case STATUS_INVALID_VIEW_SIZE:
		return "{Invalid Mapping} An attempt was made to create a view for a section that is bigger than the section."
	case STATUS_INVALID_FILE_FOR_SECTION:
		return "{Bad File} The attributes of the specified mapping file for a section of memory cannot be read."
	case STATUS_ALREADY_COMMITTED:
		return "{Already Committed} The specified address range is already committed."
	case STATUS_ACCESS_DENIED:
		return "{Access Denied} A process has requested access to an object but has not been granted those access rights."
	case STATUS_BUFFER_TOO_SMALL:
		return "{Buffer Too Small} The buffer is too small to contain the entry. No information has been written to the buffer."
	case STATUS_OBJECT_TYPE_MISMATCH:
		return "{Wrong Type} There is a mismatch between the type of object that is required by the requested operation and the type of object that is specified in the request."
	case STATUS_NONCONTINUABLE_EXCEPTION:
		return "{EXCEPTION} Cannot Continue Windows cannot continue from this exception."
	case STATUS_INVALID_DISPOSITION:
		return "An invalid exception disposition was returned by an exception handler."
	case STATUS_UNWIND:
		return "Unwind exception code."
	case STATUS_BAD_STACK:
		return "An invalid or unaligned stack was encountered during an unwind operation."
	case STATUS_INVALID_UNWIND_TARGET:
		return "An invalid unwind target was encountered during an unwind operation."
	case STATUS_NOT_LOCKED:
		return "An attempt was made to unlock a page of memory that was not locked."
	case STATUS_PARITY_ERROR:
		return "A device parity error on an I/O operation."
	case STATUS_UNABLE_TO_DECOMMIT_VM:
		return "An attempt was made to decommit uncommitted virtual memory."
	case STATUS_NOT_COMMITTED:
		return "An attempt was made to change the attributes on memory that has not been committed."
	case STATUS_INVALID_PORT_ATTRIBUTES:
		return "Invalid object attributes specified to NtCreatePort or invalid port attributes specified to NtConnectPort."
	case STATUS_PORT_MESSAGE_TOO_LONG:
		return "The length of the message that was passed to NtRequestPort or NtRequestWaitReplyPort is longer than the maximum message that is allowed by the port."
	case STATUS_INVALID_PARAMETER_MIX:
		return "An invalid combination of parameters was specified."
	case STATUS_INVALID_QUOTA_LOWER:
		return "An attempt was made to lower a quota limit below the current usage."
	case STATUS_DISK_CORRUPT_ERROR:
		return "{Corrupt Disk} The file system structure on the disk is corrupt and unusable. Run the Chkdsk utility on the volume %hs."
	case STATUS_OBJECT_NAME_INVALID:
		return "The object name is invalid."
	case STATUS_OBJECT_NAME_NOT_FOUND:
		return "The object name is not found."
	case STATUS_OBJECT_NAME_COLLISION:
		return "The object name already exists."
	case STATUS_PORT_DISCONNECTED:
		return "An attempt was made to send a message to a disconnected communication port."
	case STATUS_DEVICE_ALREADY_ATTACHED:
		return "An attempt was made to attach to a device that was already attached to another device."
	case STATUS_OBJECT_PATH_INVALID:
		return "The object path component was not a directory object."
	case STATUS_OBJECT_PATH_NOT_FOUND:
		return "{Path Not Found} The path %hs does not exist."
	case STATUS_OBJECT_PATH_SYNTAX_BAD:
		return "The object path component was not a directory object."
	case STATUS_DATA_OVERRUN:
		return "{Data Overrun} A data overrun error occurred."
	case STATUS_DATA_LATE_ERROR:
		return "{Data Late} A data late error occurred."
	case STATUS_DATA_ERROR:
		return "{Data Error} An error occurred in reading or writing data."
	case STATUS_CRC_ERROR:
		return "{Bad CRC} A cyclic redundancy check (CRC) checksum error occurred."
	case STATUS_SECTION_TOO_BIG:
		return "{Section Too Large} The specified section is too big to map the file."
	case STATUS_PORT_CONNECTION_REFUSED:
		return "The NtConnectPort request is refused."
	case STATUS_INVALID_PORT_HANDLE:
		return "The type of port handle is invalid for the operation that is requested."
	case STATUS_SHARING_VIOLATION:
		return "A file cannot be opened because the share access flags are incompatible."
	case STATUS_QUOTA_EXCEEDED:
		return "Insufficient quota exists to complete the operation."
	case STATUS_INVALID_PAGE_PROTECTION:
		return "The specified page protection was not valid."
	case STATUS_MUTANT_NOT_OWNED:
		return "An attempt to release a mutant object was made by a thread that was not the owner of the mutant object."
	case STATUS_SEMAPHORE_LIMIT_EXCEEDED:
		return "An attempt was made to release a semaphore such that its maximum count would have been exceeded."
	case STATUS_PORT_ALREADY_SET:
		return "An attempt was made to set the DebugPort or ExceptionPort of a process, but a port already exists in the process, or an attempt was made to set the CompletionPort of a file but a port was already set in the file, or an attempt was made to set the associated completion port of an ALPC port but it is already set."
	case STATUS_SECTION_NOT_IMAGE:
		return "An attempt was made to query image information on a section that does not map an image."
	case STATUS_SUSPEND_COUNT_EXCEEDED:
		return "An attempt was made to suspend a thread whose suspend count was at its maximum."
	case STATUS_THREAD_IS_TERMINATING:
		return "An attempt was made to suspend a thread that has begun termination."
	case STATUS_BAD_WORKING_SET_LIMIT:
		return "An attempt was made to set the working set limit to an invalid value (for example, the minimum greater than maximum)."
	case STATUS_INCOMPATIBLE_FILE_MAP:
		return "A section was created to map a file that is not compatible with an already existing section that maps the same file."
	case STATUS_SECTION_PROTECTION:
		return "A view to a section specifies a protection that is incompatible with the protection of the initial view."
	case STATUS_EAS_NOT_SUPPORTED:
		return "An operation involving EAs failed because the file system does not support EAs."
	case STATUS_EA_TOO_LARGE:
		return "An EA operation failed because the EA set is too large."
	case STATUS_NONEXISTENT_EA_ENTRY:
		return "An EA operation failed because the name or EA index is invalid."
	case STATUS_NO_EAS_ON_FILE:
		return "The file for which EAs were requested has no EAs."
	case STATUS_EA_CORRUPT_ERROR:
		return "The EA is corrupt and cannot be read."
	case STATUS_FILE_LOCK_CONFLICT:
		return "A requested read/write cannot be granted due to a conflicting file lock."
	case STATUS_LOCK_NOT_GRANTED:
		return "A requested file lock cannot be granted due to other existing locks."
	case STATUS_DELETE_PENDING:
		return "A non-close operation has been requested of a file object that has a delete pending."
	case STATUS_CTL_FILE_NOT_SUPPORTED:
		return "An attempt was made to set the control attribute on a file. This attribute is not supported in the destination file system."
	case STATUS_UNKNOWN_REVISION:
		return "Indicates a revision number that was encountered or specified is not one that is known by the service. It may be a more recent revision than the service is aware of."
	case STATUS_REVISION_MISMATCH:
		return "Indicates that two revision levels are incompatible."
	case STATUS_INVALID_OWNER:
		return "Indicates a particular security ID may not be assigned as the owner of an object."
	case STATUS_INVALID_PRIMARY_GROUP:
		return "Indicates a particular security ID may not be assigned as the primary group of an object."
	case STATUS_NO_IMPERSONATION_TOKEN:
		return "An attempt has been made to operate on an impersonation token by a thread that is not currently impersonating a client."
	case STATUS_CANT_DISABLE_MANDATORY:
		return "A mandatory group may not be disabled."
	case STATUS_NO_LOGON_SERVERS:
		return "No logon servers are currently available to service the logon request."
	case STATUS_NO_SUCH_LOGON_SESSION:
		return "A specified logon session does not exist. It may already have been terminated."
	case STATUS_NO_SUCH_PRIVILEGE:
		return "A specified privilege does not exist."
	case STATUS_PRIVILEGE_NOT_HELD:
		return "A required privilege is not held by the client."
	case STATUS_INVALID_ACCOUNT_NAME:
		return "The name provided is not a properly formed account name."
	case STATUS_USER_EXISTS:
		return "The specified account already exists."
	case STATUS_NO_SUCH_USER:
		return "The specified account does not exist."
	case STATUS_GROUP_EXISTS:
		return "The specified group already exists."
	case STATUS_NO_SUCH_GROUP:
		return "The specified group does not exist."
	case STATUS_MEMBER_IN_GROUP:
		return "The specified user account is already in the specified group account. Also used to indicate a group cannot be deleted because it contains a member."
	case STATUS_MEMBER_NOT_IN_GROUP:
		return "The specified user account is not a member of the specified group account."
	case STATUS_LAST_ADMIN:
		return "Indicates the requested operation would disable or delete the last remaining administration account. This is not allowed to prevent creating a situation in which the system cannot be administrated."
	case STATUS_WRONG_PASSWORD:
		return "When trying to update a password, this return status indicates that the value provided as the current password is not correct."
	case STATUS_ILL_FORMED_PASSWORD:
		return "When trying to update a password, this return status indicates that the value provided for the new password contains values that are not allowed in passwords."
	case STATUS_PASSWORD_RESTRICTION:
		return "When trying to update a password, this status indicates that some password update rule has been violated. For example, the password may not meet length criteria."
	case STATUS_LOGON_FAILURE:
		return "The attempted logon is invalid. This is either due to a bad username or authentication information."
	case STATUS_ACCOUNT_RESTRICTION:
		return "Indicates a referenced user name and authentication information are valid, but some user account restriction has prevented successful authentication (such as time-of-day restrictions)."
	case STATUS_INVALID_LOGON_HOURS:
		return "The user account has time restrictions and may not be logged onto at this time."
	case STATUS_INVALID_WORKSTATION:
		return "The user account is restricted so that it may not be used to log on from the source workstation."
	case STATUS_PASSWORD_EXPIRED:
		return "The user account password has expired."
	case STATUS_ACCOUNT_DISABLED:
		return "The referenced account is currently disabled and may not be logged on to."
	case STATUS_NONE_MAPPED:
		return "None of the information to be translated has been translated."
	case STATUS_TOO_MANY_LUIDS_REQUESTED:
		return "The number of LUIDs requested may not be allocated with a single allocation."
	case STATUS_LUIDS_EXHAUSTED:
		return "Indicates there are no more LUIDs to allocate."
	case STATUS_INVALID_SUB_AUTHORITY:
		return "Indicates the sub-authority value is invalid for the particular use."
	case STATUS_INVALID_ACL:
		return "Indicates the ACL structure is not valid."
	case STATUS_INVALID_SID:
		return "Indicates the SID structure is not valid."
	case STATUS_INVALID_SECURITY_DESCR:
		return "Indicates the SECURITY_DESCRIPTOR structure is not valid."
	case STATUS_PROCEDURE_NOT_FOUND:
		return "Indicates the specified procedure address cannot be found in the DLL."
	case STATUS_INVALID_IMAGE_FORMAT:
		return "{Bad Image} %hs is either not designed to run on Windows or it contains an error. Try installing the program again using the original installation media or contact your system administrator or the software vendor for support."
	case STATUS_NO_TOKEN:
		return "An attempt was made to reference a token that does not exist. This is typically done by referencing the token that is associated with a thread when the thread is not impersonating a client."
	case STATUS_BAD_INHERITANCE_ACL:
		return "Indicates that an attempt to build either an inherited ACL or ACE was not successful. This can be caused by a number of things. One of the more probable causes is the replacement of a CreatorId with a SID that did not fit into the ACE or ACL."
	case STATUS_RANGE_NOT_LOCKED:
		return "The range specified in NtUnlockFile was not locked."
	case STATUS_DISK_FULL:
		return "An operation failed because the disk was full."
	case STATUS_SERVER_DISABLED:
		return "The GUID allocation server is disabled at the moment."
	case STATUS_SERVER_NOT_DISABLED:
		return "The GUID allocation server is enabled at the moment."
	case STATUS_TOO_MANY_GUIDS_REQUESTED:
		return "Too many GUIDs were requested from the allocation server at once."
	case STATUS_GUIDS_EXHAUSTED:
		return "The GUIDs could not be allocated because the Authority Agent was exhausted."
	case STATUS_INVALID_ID_AUTHORITY:
		return "The value provided was an invalid value for an identifier authority."
	case STATUS_AGENTS_EXHAUSTED:
		return "No more authority agent values are available for the particular identifier authority value."
	case STATUS_INVALID_VOLUME_LABEL:
		return "An invalid volume label has been specified."
	case STATUS_SECTION_NOT_EXTENDED:
		return "A mapped section could not be extended."
	case STATUS_NOT_MAPPED_DATA:
		return "Specified section to flush does not map a data file."
	case STATUS_RESOURCE_DATA_NOT_FOUND:
		return "Indicates the specified image file did not contain a resource section."
	case STATUS_RESOURCE_TYPE_NOT_FOUND:
		return "Indicates the specified resource type cannot be found in the image file."
	case STATUS_RESOURCE_NAME_NOT_FOUND:
		return "Indicates the specified resource name cannot be found in the image file."
	case STATUS_ARRAY_BOUNDS_EXCEEDED:
		return "{EXCEPTION} Array bounds exceeded."
	case STATUS_FLOAT_DENORMAL_OPERAND:
		return "{EXCEPTION} Floating-point denormal operand."
	case STATUS_FLOAT_DIVIDE_BY_ZERO:
		return "{EXCEPTION} Floating-point division by zero."
	case STATUS_FLOAT_INEXACT_RESULT:
		return "{EXCEPTION} Floating-point inexact result."
	case STATUS_FLOAT_INVALID_OPERATION:
		return "{EXCEPTION} Floating-point invalid operation."
	case STATUS_FLOAT_OVERFLOW:
		return "{EXCEPTION} Floating-point overflow."
	case STATUS_FLOAT_STACK_CHECK:
		return "{EXCEPTION} Floating-point stack check."
	case STATUS_FLOAT_UNDERFLOW:
		return "{EXCEPTION} Floating-point underflow."
	case STATUS_INTEGER_DIVIDE_BY_ZERO:
		return "{EXCEPTION} Integer division by zero."
	case STATUS_INTEGER_OVERFLOW:
		return "{EXCEPTION} Integer overflow."
	case STATUS_PRIVILEGED_INSTRUCTION:
		return "{EXCEPTION} Privileged instruction."
	case STATUS_TOO_MANY_PAGING_FILES:
		return "An attempt was made to install more paging files than the system supports."
	case STATUS_FILE_INVALID:
		return "The volume for a file has been externally altered such that the opened file is no longer valid."
	case STATUS_ALLOTTED_SPACE_EXCEEDED:
		return "When a block of memory is allotted for future updates, such as the memory allocated to hold discretionary access control and primary group information, successive updates may exceed the amount of memory originally allotted. Because a quota may already have been charged to several processes that have handles to the object, it is not reasonable to alter the size of the allocated memory. Instead, a request that requires more memory than has been allotted must fail and the STATUS_ALLOTTED_SPACE_EXCEEDED error returned."
	case STATUS_INSUFFICIENT_RESOURCES:
		return "Insufficient system resources exist to complete the API."
	case STATUS_DFS_EXIT_PATH_FOUND:
		return "An attempt has been made to open a DFS exit path control file."
	case STATUS_DEVICE_DATA_ERROR:
		return "There are bad blocks (sectors) on the hard disk."
	case STATUS_DEVICE_NOT_CONNECTED:
		return "There is bad cabling, non-termination, or the controller is not able to obtain access to the hard disk."
	case STATUS_FREE_VM_NOT_AT_BASE:
		return "Virtual memory cannot be freed because the base address is not the base of the region and a region size of zero was specified."
	case STATUS_MEMORY_NOT_ALLOCATED:
		return "An attempt was made to free virtual memory that is not allocated."
	case STATUS_WORKING_SET_QUOTA:
		return "The working set is not big enough to allow the requested pages to be locked."
	case STATUS_MEDIA_WRITE_PROTECTED:
		return "{Write Protect Error} The disk cannot be written to because it is write-protected. Remove the write protection from the volume %hs in drive %hs."
	case STATUS_DEVICE_NOT_READY:
		return "{Drive Not Ready} The drive is not ready for use; its door may be open. Check drive %hs and make sure that a disk is inserted and that the drive door is closed."
	case STATUS_INVALID_GROUP_ATTRIBUTES:
		return "The specified attributes are invalid or are incompatible with the attributes for the group as a whole."
	case STATUS_BAD_IMPERSONATION_LEVEL:
		return "A specified impersonation level is invalid. Also used to indicate that a required impersonation level was not provided."
	case STATUS_CANT_OPEN_ANONYMOUS:
		return "An attempt was made to open an anonymous-level token. Anonymous tokens may not be opened."
	case STATUS_BAD_VALIDATION_CLASS:
		return "The validation information class requested was invalid."
	case STATUS_BAD_TOKEN_TYPE:
		return "The type of a token object is inappropriate for its attempted use."
	case STATUS_BAD_MASTER_BOOT_RECORD:
		return "The type of a token object is inappropriate for its attempted use."
	case STATUS_INSTRUCTION_MISALIGNMENT:
		return "An attempt was made to execute an instruction at an unaligned address and the host system does not support unaligned instruction references."
	case STATUS_INSTANCE_NOT_AVAILABLE:
		return "The maximum named pipe instance count has been reached."
	case STATUS_PIPE_NOT_AVAILABLE:
		return "An instance of a named pipe cannot be found in the listening state."
	case STATUS_INVALID_PIPE_STATE:
		return "The named pipe is not in the connected or closing state."
	case STATUS_PIPE_BUSY:
		return "The specified pipe is set to complete operations and there are current I/O operations queued so that it cannot be changed to queue operations."
	case STATUS_ILLEGAL_FUNCTION:
		return "The specified handle is not open to the server end of the named pipe."
	case STATUS_PIPE_DISCONNECTED:
		return "The specified named pipe is in the disconnected state."
	case STATUS_PIPE_CLOSING:
		return "The specified named pipe is in the closing state."
	case STATUS_PIPE_CONNECTED:
		return "The specified named pipe is in the connected state."
	case STATUS_PIPE_LISTENING:
		return "The specified named pipe is in the listening state."
	case STATUS_INVALID_READ_MODE:
		return "The specified named pipe is not in message mode."
	case STATUS_IO_TIMEOUT:
		return "{Device Timeout} The specified I/O operation on %hs was not completed before the time-out period expired."
	case STATUS_FILE_FORCED_CLOSED:
		return "The specified file has been closed by another process."
	case STATUS_PROFILING_NOT_STARTED:
		return "Profiling is not started."
	case STATUS_PROFILING_NOT_STOPPED:
		return "Profiling is not stopped."
	case STATUS_COULD_NOT_INTERPRET:
		return "The passed ACL did not contain the minimum required information."
	case STATUS_FILE_IS_A_DIRECTORY:
		return "The file that was specified as a target is a directory, and the caller specified that it could be anything but a directory."
	case STATUS_NOT_SUPPORTED:
		return "The request is not supported."
	case STATUS_REMOTE_NOT_LISTENING:
		return "This remote computer is not listening."
	case STATUS_DUPLICATE_NAME:
		return "A duplicate name exists on the network."
	case STATUS_BAD_NETWORK_PATH:
		return "The network path cannot be located."
	case STATUS_NETWORK_BUSY:
		return "The network is busy."
	case STATUS_DEVICE_DOES_NOT_EXIST:
		return "This device does not exist."
	case STATUS_TOO_MANY_COMMANDS:
		return "The network BIOS command limit has been reached."
	case STATUS_ADAPTER_HARDWARE_ERROR:
		return "An I/O adapter hardware error has occurred."
	case STATUS_INVALID_NETWORK_RESPONSE:
		return "The network responded incorrectly."
	case STATUS_UNEXPECTED_NETWORK_ERROR:
		return "An unexpected network error occurred."
	case STATUS_BAD_REMOTE_ADAPTER:
		return "The remote adapter is not compatible."
	case STATUS_PRINT_QUEUE_FULL:
		return "The print queue is full."
	case STATUS_NO_SPOOL_SPACE:
		return "Space to store the file that is waiting to be printed is not available on the server."
	case STATUS_PRINT_CANCELLED:
		return "The requested print file has been canceled."
	case STATUS_NETWORK_NAME_DELETED:
		return "The network name was deleted."
	case STATUS_NETWORK_ACCESS_DENIED:
		return "Network access is denied."
	case STATUS_BAD_DEVICE_TYPE:
		return "{Incorrect Network Resource Type} The specified device type (LPT, for example) conflicts with the actual device type on the remote resource."
	case STATUS_BAD_NETWORK_NAME:
		return "{Network Name Not Found} The specified share name cannot be found on the remote server."
	case STATUS_TOO_MANY_NAMES:
		return "The name limit for the network adapter card of the local computer was exceeded."
	case STATUS_TOO_MANY_SESSIONS:
		return "The network BIOS session limit was exceeded."
	case STATUS_SHARING_PAUSED:
		return "File sharing has been temporarily paused."
	case STATUS_REQUEST_NOT_ACCEPTED:
		return "No more connections can be made to this remote computer at this time because the computer has already accepted the maximum number of connections."
	case STATUS_REDIRECTOR_PAUSED:
		return "Print or disk redirection is temporarily paused."
	case STATUS_NET_WRITE_FAULT:
		return "A network data fault occurred."
	case STATUS_PROFILING_AT_LIMIT:
		return "The number of active profiling objects is at the maximum and no more may be started."
	case STATUS_NOT_SAME_DEVICE:
		return "{Incorrect Volume} The destination file of a rename request is located on a different device than the source of the rename request."
	case STATUS_FILE_RENAMED:
		return "The specified file has been renamed and thus cannot be modified."
	case STATUS_VIRTUAL_CIRCUIT_CLOSED:
		return "{Network Request Timeout} The session with a remote server has been disconnected because the time-out interval for a request has expired."
	case STATUS_NO_SECURITY_ON_OBJECT:
		return "Indicates an attempt was made to operate on the security of an object that does not have security associated with it."
	case STATUS_CANT_WAIT:
		return "Used to indicate that an operation cannot continue without blocking for I/O."
	case STATUS_PIPE_EMPTY:
		return "Used to indicate that a read operation was done on an empty pipe."
	case STATUS_CANT_ACCESS_DOMAIN_INFO:
		return "Configuration information could not be read from the domain controller, either because the machine is unavailable or access has been denied."
	case STATUS_CANT_TERMINATE_SELF:
		return "Indicates that a thread attempted to terminate itself by default (called NtTerminateThread with NULL) and it was the last thread in the current process."
	case STATUS_INVALID_SERVER_STATE:
		return "Indicates the Sam Server was in the wrong state to perform the desired operation."
	case STATUS_INVALID_DOMAIN_STATE:
		return "Indicates the domain was in the wrong state to perform the desired operation."
	case STATUS_INVALID_DOMAIN_ROLE:
		return "This operation is only allowed for the primary domain controller of the domain."
	case STATUS_NO_SUCH_DOMAIN:
		return "The specified domain did not exist."
	case STATUS_DOMAIN_EXISTS:
		return "The specified domain already exists."
	case STATUS_DOMAIN_LIMIT_EXCEEDED:
		return "An attempt was made to exceed the limit on the number of domains per server for this release."
	case STATUS_OPLOCK_NOT_GRANTED:
		return "An error status returned when the opportunistic lock (oplock) request is denied."
	case STATUS_INVALID_OPLOCK_PROTOCOL:
		return "An error status returned when an invalid opportunistic lock (oplock) acknowledgment is received by a file system."
	case STATUS_INTERNAL_DB_CORRUPTION:
		return "This error indicates that the requested operation cannot be completed due to a catastrophic media failure or an on-disk data structure corruption."
	case STATUS_INTERNAL_ERROR:
		return "An internal error occurred."
	case STATUS_GENERIC_NOT_MAPPED:
		return "Indicates generic access types were contained in an access mask which should already be mapped to non-generic access types."
	case STATUS_BAD_DESCRIPTOR_FORMAT:
		return "Indicates a security descriptor is not in the necessary format (absolute or self-relative)."
	case STATUS_INVALID_USER_BUFFER:
		return "An access to a user buffer failed at an expected point in time. This code is defined because the caller does not want to accept STATUS_ACCESS_VIOLATION in its filter."
	case STATUS_UNEXPECTED_IO_ERROR:
		return "If an I/O error that is not defined in the standard FsRtl filter is returned, it is converted to the following error, which is guaranteed to be in the filter. In this case, information is lost; however, the filter correctly handles the exception."
	case STATUS_UNEXPECTED_MM_CREATE_ERR:
		return "If an MM error that is not defined in the standard FsRtl filter is returned, it is converted to one of the following errors, which are guaranteed to be in the filter. In this case, information is lost; however, the filter correctly handles the exception."
	case STATUS_UNEXPECTED_MM_MAP_ERROR:
		return "If an MM error that is not defined in the standard FsRtl filter is returned, it is converted to one of the following errors, which are guaranteed to be in the filter. In this case, information is lost; however, the filter correctly handles the exception."
	case STATUS_UNEXPECTED_MM_EXTEND_ERR:
		return "If an MM error that is not defined in the standard FsRtl filter is returned, it is converted to one of the following errors, which are guaranteed to be in the filter. In this case, information is lost; however, the filter correctly handles the exception."
	case STATUS_NOT_LOGON_PROCESS:
		return "The requested action is restricted for use by logon processes only. The calling process has not registered as a logon process."
	case STATUS_LOGON_SESSION_EXISTS:
		return "An attempt has been made to start a new session manager or LSA logon session by using an ID that is already in use."
	case STATUS_INVALID_PARAMETER_1:
		return "An invalid parameter was passed to a service or function as the first argument."
	case STATUS_INVALID_PARAMETER_2:
		return "An invalid parameter was passed to a service or function as the second argument."
	case STATUS_INVALID_PARAMETER_3:
		return "An invalid parameter was passed to a service or function as the third argument."
	case STATUS_INVALID_PARAMETER_4:
		return "An invalid parameter was passed to a service or function as the fourth argument."
	case STATUS_INVALID_PARAMETER_5:
		return "An invalid parameter was passed to a service or function as the fifth argument."
	case STATUS_INVALID_PARAMETER_6:
		return "An invalid parameter was passed to a service or function as the sixth argument."
	case STATUS_INVALID_PARAMETER_7:
		return "An invalid parameter was passed to a service or function as the seventh argument."
	case STATUS_INVALID_PARAMETER_8:
		return "An invalid parameter was passed to a service or function as the eighth argument."
	case STATUS_INVALID_PARAMETER_9:
		return "An invalid parameter was passed to a service or function as the ninth argument."
	case STATUS_INVALID_PARAMETER_10:
		return "An invalid parameter was passed to a service or function as the tenth argument."
	case STATUS_INVALID_PARAMETER_11:
		return "An invalid parameter was passed to a service or function as the eleventh argument."
	case STATUS_INVALID_PARAMETER_12:
		return "An invalid parameter was passed to a service or function as the twelfth argument."
	case STATUS_REDIRECTOR_NOT_STARTED:
		return "An attempt was made to access a network file, but the network software was not yet started."
	case STATUS_REDIRECTOR_STARTED:
		return "An attempt was made to start the redirector, but the redirector has already been started."
	case STATUS_STACK_OVERFLOW:
		return "A new guard page for the stack cannot be created."
	case STATUS_NO_SUCH_PACKAGE:
		return "A specified authentication package is unknown."
	case STATUS_BAD_FUNCTION_TABLE:
		return "A malformed function table was encountered during an unwind operation."
	case STATUS_VARIABLE_NOT_FOUND:
		return "Indicates the specified environment variable name was not found in the specified environment block."
	case STATUS_DIRECTORY_NOT_EMPTY:
		return "Indicates that the directory trying to be deleted is not empty."
	case STATUS_FILE_CORRUPT_ERROR:
		return "{Corrupt File} The file or directory %hs is corrupt and unreadable. Run the Chkdsk utility."
	case STATUS_NOT_A_DIRECTORY:
		return "A requested opened file is not a directory."
	case STATUS_BAD_LOGON_SESSION_STATE:
		return "The logon session is not in a state that is consistent with the requested operation."
	case STATUS_LOGON_SESSION_COLLISION:
		return "An internal LSA error has occurred. An authentication package has requested the creation of a logon session but the ID of an already existing logon session has been specified."
	case STATUS_NAME_TOO_LONG:
		return "A specified name string is too long for its intended use."
	case STATUS_FILES_OPEN:
		return "The user attempted to force close the files on a redirected drive, but there were opened files on the drive, and the user did not specify a sufficient level of force."
	case STATUS_CONNECTION_IN_USE:
		return "The user attempted to force close the files on a redirected drive, but there were opened directories on the drive, and the user did not specify a sufficient level of force."
	case STATUS_MESSAGE_NOT_FOUND:
		return "RtlFindMessage could not locate the requested message ID in the message table resource."
	case STATUS_PROCESS_IS_TERMINATING:
		return "An attempt was made to duplicate an object handle into or out of an exiting process."
	case STATUS_INVALID_LOGON_TYPE:
		return "Indicates an invalid value has been provided for the LogonType requested."
	case STATUS_NO_GUID_TRANSLATION:
		return "Indicates that an attempt was made to assign protection to a file system file or directory and one of the SIDs in the security descriptor could not be translated into a GUID that could be stored by the file system. This causes the protection attempt to fail, which may cause a file creation attempt to fail."
	case STATUS_CANNOT_IMPERSONATE:
		return "Indicates that an attempt has been made to impersonate via a named pipe that has not yet been read from."
	case STATUS_IMAGE_ALREADY_LOADED:
		return "Indicates that the specified image is already loaded."
	case STATUS_NO_LDT:
		return "Indicates that an attempt was made to change the size of the LDT for a process that has no LDT."
	case STATUS_INVALID_LDT_SIZE:
		return "Indicates that an attempt was made to grow an LDT by setting its size, or that the size was not an even number of selectors."
	case STATUS_INVALID_LDT_OFFSET:
		return "Indicates that the starting value for the LDT information was not an integral multiple of the selector size."
	case STATUS_INVALID_LDT_DESCRIPTOR:
		return "Indicates that the user supplied an invalid descriptor when trying to set up LDT descriptors."
	case STATUS_INVALID_IMAGE_NE_FORMAT:
		return "The specified image file did not have the correct format. It appears to be NE format."
	case STATUS_RXACT_INVALID_STATE:
		return "Indicates that the transaction state of a registry subtree is incompatible with the requested operation. For example, a request has been made to start a new transaction with one already in progress, or a request has been made to apply a transaction when one is not currently in progress."
	case STATUS_RXACT_COMMIT_FAILURE:
		return "Indicates an error has occurred during a registry transaction commit. The database has been left in an unknown, but probably inconsistent, state. The state of the registry transaction is left as COMMITTING."
	case STATUS_MAPPED_FILE_SIZE_ZERO:
		return "An attempt was made to map a file of size zero with the maximum size specified as zero."
	case STATUS_TOO_MANY_OPENED_FILES:
		return "Too many files are opened on a remote server. This error should only be returned by the Windows redirector on a remote drive."
	case STATUS_CANCELLED:
		return "The I/O request was canceled."
	case STATUS_CANNOT_DELETE:
		return "An attempt has been made to remove a file or directory that cannot be deleted."
	case STATUS_INVALID_COMPUTER_NAME:
		return "Indicates a name that was specified as a remote computer name is syntactically invalid."
	case STATUS_FILE_DELETED:
		return "An I/O request other than close was performed on a file after it was deleted, which can only happen to a request that did not complete before the last handle was closed via NtClose."
	case STATUS_SPECIAL_ACCOUNT:
		return "Indicates an operation that is incompatible with built-in accounts has been attempted on a built-in (special) SAM account. For example, built-in accounts cannot be deleted."
	case STATUS_SPECIAL_GROUP:
		return "The operation requested may not be performed on the specified group because it is a built-in special group."
	case STATUS_SPECIAL_USER:
		return "The operation requested may not be performed on the specified user because it is a built-in special user."
	case STATUS_MEMBERS_PRIMARY_GROUP:
		return "Indicates a member cannot be removed from a group because the group is currently the member's primary group."
	case STATUS_FILE_CLOSED:
		return "An I/O request other than close and several other special case operations was attempted using a file object that had already been closed."
	case STATUS_TOO_MANY_THREADS:
		return "Indicates a process has too many threads to perform the requested action. For example, assignment of a primary token may only be performed when a process has zero or one threads."
	case STATUS_THREAD_NOT_IN_PROCESS:
		return "An attempt was made to operate on a thread within a specific process, but the specified thread is not in the specified process."
	case STATUS_TOKEN_ALREADY_IN_USE:
		return "An attempt was made to establish a token for use as a primary token but the token is already in use. A token can only be the primary token of one process at a time."
	case STATUS_PAGEFILE_QUOTA_EXCEEDED:
		return "The page file quota was exceeded."
	case STATUS_COMMITMENT_LIMIT:
		return "{Out of Virtual Memory} Your system is low on virtual memory. To ensure that Windows runs correctly, increase the size of your virtual memory paging file. For more information, see Help."
	case STATUS_INVALID_IMAGE_LE_FORMAT:
		return "The specified image file did not have the correct format: it appears to be LE format."
	case STATUS_INVALID_IMAGE_NOT_MZ:
		return "The specified image file did not have the correct format: it did not have an initial MZ."
	case STATUS_INVALID_IMAGE_PROTECT:
		return "The specified image file did not have the correct format: it did not have a proper e_lfarlc in the MZ header."
	case STATUS_INVALID_IMAGE_WIN_16:
		return "The specified image file did not have the correct format: it appears to be a 16-bit Windows image."
	case STATUS_LOGON_SERVER_CONFLICT:
		return "The Netlogon service cannot start because another Netlogon service running in the domain conflicts with the specified role."
	case STATUS_TIME_DIFFERENCE_AT_DC:
		return "The time at the primary domain controller is different from the time at the backup domain controller or member server by too large an amount."
	case STATUS_SYNCHRONIZATION_REQUIRED:
		return "The SAM database on a Windows Server operating system is significantly out of synchronization with the copy on the domain controller. A complete synchronization is required."
	case STATUS_DLL_NOT_FOUND:
		return "{Unable To Locate Component} This application has failed to start because %hs was not found. Reinstalling the application may fix this problem."
	case STATUS_OPEN_FAILED:
		return "The NtCreateFile API failed. This error should never be returned to an application; it is a place holder for the Windows LAN Manager Redirector to use in its internal error-mapping routines."
	case STATUS_IO_PRIVILEGE_FAILED:
		return "{Privilege Failed} The I/O permissions for the process could not be changed."
	case STATUS_ORDINAL_NOT_FOUND:
		return "{Ordinal Not Found} The ordinal %ld could not be located in the dynamic link library %hs."
	case STATUS_ENTRYPOINT_NOT_FOUND:
		return "{Entry Point Not Found} The procedure entry point %hs could not be located in the dynamic link library %hs."
	case STATUS_CONTROL_C_EXIT:
		return "{Application Exit by CTRL+C} The application terminated as a result of a CTRL+C."
	case STATUS_LOCAL_DISCONNECT:
		return "{Virtual Circuit Closed} The network transport on your computer has closed a network connection. There may or may not be I/O requests outstanding."
	case STATUS_REMOTE_DISCONNECT:
		return "{Virtual Circuit Closed} The network transport on a remote computer has closed a network connection. There may or may not be I/O requests outstanding."
	case STATUS_REMOTE_RESOURCES:
		return "{Insufficient Resources on Remote Computer} The remote computer has insufficient resources to complete the network request. For example, the remote computer may not have enough available memory to carry out the request at this time."
	case STATUS_LINK_FAILED:
		return "{Virtual Circuit Closed} An existing connection (virtual circuit) has been broken at the remote computer. There is probably something wrong with the network software protocol or the network hardware on the remote computer."
	case STATUS_LINK_TIMEOUT:
		return "{Virtual Circuit Closed} The network transport on your computer has closed a network connection because it had to wait too long for a response from the remote computer."
	case STATUS_INVALID_CONNECTION:
		return "The connection handle that was given to the transport was invalid."
	case STATUS_INVALID_ADDRESS:
		return "The address handle that was given to the transport was invalid."
	case STATUS_DLL_INIT_FAILED:
		return "{DLL Initialization Failed} Initialization of the dynamic link library %hs failed. The process is terminating abnormally."
	case STATUS_MISSING_SYSTEMFILE:
		return "{Missing System File} The required system file %hs is bad or missing."
	case STATUS_UNHANDLED_EXCEPTION:
		return "{Application Error} The exception %s (0x%08lx) occurred in the application at location 0x%08lx."
	case STATUS_APP_INIT_FAILURE:
		return "{Application Error} The application failed to initialize properly (0x%lx). Click OK to terminate the application."
	case STATUS_PAGEFILE_CREATE_FAILED:
		return "{Unable to Create Paging File} The creation of the paging file %hs failed (%lx). The requested size was %ld."
	case STATUS_NO_PAGEFILE:
		return "{No Paging File Specified} No paging file was specified in the system configuration."
	case STATUS_INVALID_LEVEL:
		return "{Incorrect System Call Level} An invalid level was passed into the specified system call."
	case STATUS_WRONG_PASSWORD_CORE:
		return "{Incorrect Password to LAN Manager Server} You specified an incorrect password to a LAN Manager 2.x or MS-NET server."
	case STATUS_ILLEGAL_FLOAT_CONTEXT:
		return "{EXCEPTION} A real-mode application issued a floating-point instruction and floating-point hardware is not present."
	case STATUS_PIPE_BROKEN:
		return "The pipe operation has failed because the other end of the pipe has been closed."
	case STATUS_REGISTRY_CORRUPT:
		return "{The Registry Is Corrupt} The structure of one of the files that contains registry data is corrupt; the image of the file in memory is corrupt; or the file could not be recovered because the alternate copy or log was absent or corrupt."
	case STATUS_REGISTRY_IO_FAILED:
		return "An I/O operation initiated by the Registry failed and cannot be recovered. The registry could not read in, write out, or flush one of the files that contain the system's image of the registry."
	case STATUS_NO_EVENT_PAIR:
		return "An event pair synchronization operation was performed using the thread-specific client/server event pair object, but no event pair object was associated with the thread."
	case STATUS_UNRECOGNIZED_VOLUME:
		return "The volume does not contain a recognized file system. Be sure that all required file system drivers are loaded and that the volume is not corrupt."
	case STATUS_SERIAL_NO_DEVICE_INITED:
		return "No serial device was successfully initialized. The serial driver will unload."
	case STATUS_NO_SUCH_ALIAS:
		return "The specified local group does not exist."
	case STATUS_MEMBER_NOT_IN_ALIAS:
		return "The specified account name is not a member of the group."
	case STATUS_MEMBER_IN_ALIAS:
		return "The specified account name is already a member of the group."
	case STATUS_ALIAS_EXISTS:
		return "The specified local group already exists."
	case STATUS_LOGON_NOT_GRANTED:
		return "A requested type of logon (for example, interactive, network, and service) is not granted by the local security policy of the target system. Ask the system administrator to grant the necessary form of logon."
	case STATUS_TOO_MANY_SECRETS:
		return "The maximum number of secrets that may be stored in a single system was exceeded. The length and number of secrets is limited to satisfy U.S. State Department export restrictions."
	case STATUS_SECRET_TOO_LONG:
		return "The length of a secret exceeds the maximum allowable length. The length and number of secrets is limited to satisfy U.S. State Department export restrictions."
	case STATUS_INTERNAL_DB_ERROR:
		return "The local security authority (LSA) database contains an internal inconsistency."
	case STATUS_FULLSCREEN_MODE:
		return "The requested operation cannot be performed in full-screen mode."
	case STATUS_TOO_MANY_CONTEXT_IDS:
		return "During a logon attempt, the user's security context accumulated too many security IDs. This is a very unusual situation. Remove the user from some global or local groups to reduce the number of security IDs to incorporate into the security context."
	case STATUS_LOGON_TYPE_NOT_GRANTED:
		return "A user has requested a type of logon (for example, interactive or network) that has not been granted. An administrator has control over who may logon interactively and through the network."
	case STATUS_NOT_REGISTRY_FILE:
		return "The system has attempted to load or restore a file into the registry, and the specified file is not in the format of a registry file."
	case STATUS_NT_CROSS_ENCRYPTION_REQUIRED:
		return "An attempt was made to change a user password in the security account manager without providing the necessary Windows cross-encrypted password."
	case STATUS_DOMAIN_CTRLR_CONFIG_ERROR:
		return "A Windows Server has an incorrect configuration."
	case STATUS_FT_MISSING_MEMBER:
		return "An attempt was made to explicitly access the secondary copy of information via a device control to the fault tolerance driver and the secondary copy is not present in the system."
	case STATUS_ILL_FORMED_SERVICE_ENTRY:
		return "A configuration registry node that represents a driver service entry was ill-formed and did not contain the required value entries."
	case STATUS_ILLEGAL_CHARACTER:
		return "An illegal character was encountered. For a multibyte character set, this includes a lead byte without a succeeding trail byte. For the Unicode character set this includes the characters 0xFFFF and 0xFFFE."
	case STATUS_UNMAPPABLE_CHARACTER:
		return "No mapping for the Unicode character exists in the target multibyte code page."
	case STATUS_UNDEFINED_CHARACTER:
		return "The Unicode character is not defined in the Unicode character set that is installed on the system."
	case STATUS_FLOPPY_VOLUME:
		return "The paging file cannot be created on a floppy disk."
	case STATUS_FLOPPY_ID_MARK_NOT_FOUND:
		return "{Floppy Disk Error} While accessing a floppy disk, an ID address mark was not found."
	case STATUS_FLOPPY_WRONG_CYLINDER:
		return "{Floppy Disk Error} While accessing a floppy disk, the track address from the sector ID field was found to be different from the track address that is maintained by the controller."
	case STATUS_FLOPPY_UNKNOWN_ERROR:
		return "{Floppy Disk Error} The floppy disk controller reported an error that is not recognized by the floppy disk driver."
	case STATUS_FLOPPY_BAD_REGISTERS:
		return "{Floppy Disk Error} While accessing a floppy-disk, the controller returned inconsistent results via its registers."
	case STATUS_DISK_RECALIBRATE_FAILED:
		return "{Hard Disk Error} While accessing the hard disk, a recalibrate operation failed, even after retries."
	case STATUS_DISK_OPERATION_FAILED:
		return "{Hard Disk Error} While accessing the hard disk, a disk operation failed even after retries."
	case STATUS_DISK_RESET_FAILED:
		return "{Hard Disk Error} While accessing the hard disk, a disk controller reset was needed, but even that failed."
	case STATUS_SHARED_IRQ_BUSY:
		return "An attempt was made to open a device that was sharing an interrupt request (IRQ) with other devices. At least one other device that uses that IRQ was already opened. Two concurrent opens of devices that share an IRQ and only work via interrupts is not supported for the particular bus type that the devices use."
	case STATUS_FT_ORPHANING:
		return "{FT Orphaning} A disk that is part of a fault-tolerant volume can no longer be accessed."
	case STATUS_BIOS_FAILED_TO_CONNECT_INTERRUPT:
		return "The basic input/output system (BIOS) failed to connect a system interrupt to the device or bus for which the device is connected."
	case STATUS_PARTITION_FAILURE:
		return "The tape could not be partitioned."
	case STATUS_INVALID_BLOCK_LENGTH:
		return "When accessing a new tape of a multi-volume partition, the current blocksize is incorrect."
	case STATUS_DEVICE_NOT_PARTITIONED:
		return "The tape partition information could not be found when loading a tape."
	case STATUS_UNABLE_TO_LOCK_MEDIA:
		return "An attempt to lock the eject media mechanism failed."
	case STATUS_UNABLE_TO_UNLOAD_MEDIA:
		return "An attempt to unload media failed."
	case STATUS_EOM_OVERFLOW:
		return "The physical end of tape was detected."
	case STATUS_NO_MEDIA:
		return "{No Media} There is no media in the drive. Insert media into drive %hs."
	case STATUS_NO_SUCH_MEMBER:
		return "A member could not be added to or removed from the local group because the member does not exist."
	case STATUS_INVALID_MEMBER:
		return "A new member could not be added to a local group because the member has the wrong account type."
	case STATUS_KEY_DELETED:
		return "An illegal operation was attempted on a registry key that has been marked for deletion."
	case STATUS_NO_LOG_SPACE:
		return "The system could not allocate the required space in a registry log."
	case STATUS_TOO_MANY_SIDS:
		return "Too many SIDs have been specified."
	case STATUS_LM_CROSS_ENCRYPTION_REQUIRED:
		return "An attempt was made to change a user password in the security account manager without providing the necessary LM cross-encrypted password."
	case STATUS_KEY_HAS_CHILDREN:
		return "An attempt was made to create a symbolic link in a registry key that already has subkeys or values."
	case STATUS_CHILD_MUST_BE_VOLATILE:
		return "An attempt was made to create a stable subkey under a volatile parent key."
	case STATUS_DEVICE_CONFIGURATION_ERROR:
		return "The I/O device is configured incorrectly or the configuration parameters to the driver are incorrect."
	case STATUS_DRIVER_INTERNAL_ERROR:
		return "An error was detected between two drivers or within an I/O driver."
	case STATUS_INVALID_DEVICE_STATE:
		return "The device is not in a valid state to perform this request."
	case STATUS_IO_DEVICE_ERROR:
		return "The I/O device reported an I/O error."
	case STATUS_DEVICE_PROTOCOL_ERROR:
		return "A protocol error was detected between the driver and the device."
	case STATUS_BACKUP_CONTROLLER:
		return "This operation is only allowed for the primary domain controller of the domain."
	case STATUS_LOG_FILE_FULL:
		return "The log file space is insufficient to support this operation."
	case STATUS_TOO_LATE:
		return "A write operation was attempted to a volume after it was dismounted."
	case STATUS_NO_TRUST_LSA_SECRET:
		return "The workstation does not have a trust secret for the primary domain in the local LSA database."
	case STATUS_NO_TRUST_SAM_ACCOUNT:
		return "The SAM database on the Windows Server does not have a computer account for this workstation trust relationship."
	case STATUS_TRUSTED_DOMAIN_FAILURE:
		return "The logon request failed because the trust relationship between the primary domain and the trusted domain failed."
	case STATUS_TRUSTED_RELATIONSHIP_FAILURE:
		return "The logon request failed because the trust relationship between this workstation and the primary domain failed."
	case STATUS_EVENTLOG_FILE_CORRUPT:
		return "The Eventlog log file is corrupt."
	case STATUS_EVENTLOG_CANT_START:
		return "No Eventlog log file could be opened. The Eventlog service did not start."
	case STATUS_TRUST_FAILURE:
		return "The network logon failed. This may be because the validation authority cannot be reached."
	case STATUS_MUTANT_LIMIT_EXCEEDED:
		return "An attempt was made to acquire a mutant such that its maximum count would have been exceeded."
	case STATUS_NETLOGON_NOT_STARTED:
		return "An attempt was made to logon, but the NetLogon service was not started."
	case STATUS_ACCOUNT_EXPIRED:
		return "The user account has expired."
	case STATUS_POSSIBLE_DEADLOCK:
		return "{EXCEPTION} Possible deadlock condition."
	case STATUS_NETWORK_CREDENTIAL_CONFLICT:
		return "Multiple connections to a server or shared resource by the same user, using more than one user name, are not allowed. Disconnect all previous connections to the server or shared resource and try again."
	case STATUS_REMOTE_SESSION_LIMIT:
		return "An attempt was made to establish a session to a network server, but there are already too many sessions established to that server."
	case STATUS_EVENTLOG_FILE_CHANGED:
		return "The log file has changed between reads."
	case STATUS_NOLOGON_INTERDOMAIN_TRUST_ACCOUNT:
		return "The account used is an interdomain trust account. Use your global user account or local user account to access this server."
	case STATUS_NOLOGON_WORKSTATION_TRUST_ACCOUNT:
		return "The account used is a computer account. Use your global user account or local user account to access this server."
	case STATUS_NOLOGON_SERVER_TRUST_ACCOUNT:
		return "The account used is a server trust account. Use your global user account or local user account to access this server."
	case STATUS_DOMAIN_TRUST_INCONSISTENT:
		return "The name or SID of the specified domain is inconsistent with the trust information for that domain."
	case STATUS_FS_DRIVER_REQUIRED:
		return "A volume has been accessed for which a file system driver is required that has not yet been loaded."
	case STATUS_IMAGE_ALREADY_LOADED_AS_DLL:
		return "Indicates that the specified image is already loaded as a DLL."
	case STATUS_INCOMPATIBLE_WITH_GLOBAL_SHORT_NAME_REGISTRY_SETTING:
		return "Short name settings may not be changed on this volume due to the global registry setting."
	case STATUS_SHORT_NAMES_NOT_ENABLED_ON_VOLUME:
		return "Short names are not enabled on this volume."
	case STATUS_SECURITY_STREAM_IS_INCONSISTENT:
		return "The security stream for the given volume is in an inconsistent state. Please run CHKDSK on the volume."
	case STATUS_INVALID_LOCK_RANGE:
		return "A requested file lock operation cannot be processed due to an invalid byte range."
	case STATUS_INVALID_ACE_CONDITION:
		return "The specified access control entry (ACE) contains an invalid condition."
	case STATUS_IMAGE_SUBSYSTEM_NOT_PRESENT:
		return "The subsystem needed to support the image type is not present."
	case STATUS_NOTIFICATION_GUID_ALREADY_DEFINED:
		return "The specified file already has a notification GUID associated with it."
	case STATUS_NETWORK_OPEN_RESTRICTION:
		return "A remote open failed because the network open restrictions were not satisfied."
	case STATUS_NO_USER_SESSION_KEY:
		return "There is no user session key for the specified logon session."
	case STATUS_USER_SESSION_DELETED:
		return "The remote user session has been deleted."
	case STATUS_RESOURCE_LANG_NOT_FOUND:
		return "Indicates the specified resource language ID cannot be found in the image file."
	case STATUS_INSUFF_SERVER_RESOURCES:
		return "Insufficient server resources exist to complete the request."
	case STATUS_INVALID_BUFFER_SIZE:
		return "The size of the buffer is invalid for the specified operation."
	case STATUS_INVALID_ADDRESS_COMPONENT:
		return "The transport rejected the specified network address as invalid."
	case STATUS_INVALID_ADDRESS_WILDCARD:
		return "The transport rejected the specified network address due to invalid use of a wildcard."
	case STATUS_TOO_MANY_ADDRESSES:
		return "The transport address could not be opened because all the available addresses are in use."
	case STATUS_ADDRESS_ALREADY_EXISTS:
		return "The transport address could not be opened because it already exists."
	case STATUS_ADDRESS_CLOSED:
		return "The transport address is now closed."
	case STATUS_CONNECTION_DISCONNECTED:
		return "The transport connection is now disconnected."
	case STATUS_CONNECTION_RESET:
		return "The transport connection has been reset."
	case STATUS_TOO_MANY_NODES:
		return "The transport cannot dynamically acquire any more nodes."
	case STATUS_TRANSACTION_ABORTED:
		return "The transport aborted a pending transaction."
	case STATUS_TRANSACTION_TIMED_OUT:
		return "The transport timed out a request that is waiting for a response."
	case STATUS_TRANSACTION_NO_RELEASE:
		return "The transport did not receive a release for a pending response."
	case STATUS_TRANSACTION_NO_MATCH:
		return "The transport did not find a transaction that matches the specific token."
	case STATUS_TRANSACTION_RESPONDED:
		return "The transport had previously responded to a transaction request."
	case STATUS_TRANSACTION_INVALID_ID:
		return "The transport does not recognize the specified transaction request ID."
	case STATUS_TRANSACTION_INVALID_TYPE:
		return "The transport does not recognize the specified transaction request type."
	case STATUS_NOT_SERVER_SESSION:
		return "The transport can only process the specified request on the server side of a session."
	case STATUS_NOT_CLIENT_SESSION:
		return "The transport can only process the specified request on the client side of a session."
	case STATUS_CANNOT_LOAD_REGISTRY_FILE:
		return "{Registry File Failure} The registry cannot load the hive (file): %hs or its log or alternate. It is corrupt, absent, or not writable."
	case STATUS_DEBUG_ATTACH_FAILED:
		return "{Unexpected Failure in DebugActiveProcess} An unexpected failure occurred while processing a DebugActiveProcess API request. You may choose OK to terminate the process, or Cancel to ignore the error."
	case STATUS_SYSTEM_PROCESS_TERMINATED:
		return "{Fatal System Error} The %hs system process terminated unexpectedly with a status of 0x%08x (0x%08x 0x%08x). The system has been shut down."
	case STATUS_DATA_NOT_ACCEPTED:
		return "{Data Not Accepted} The TDI client could not handle the data received during an indication."
	case STATUS_NO_BROWSER_SERVERS_FOUND:
		return "{Unable to Retrieve Browser Server List} The list of servers for this workgroup is not currently available."
	case STATUS_VDM_HARD_ERROR:
		return "NTVDM encountered a hard error."
	case STATUS_DRIVER_CANCEL_TIMEOUT:
		return "{Cancel Timeout} The driver %hs failed to complete a canceled I/O request in the allotted time."
	case STATUS_REPLY_MESSAGE_MISMATCH:
		return "{Reply Message Mismatch} An attempt was made to reply to an LPC message, but the thread specified by the client ID in the message was not waiting on that message."
	case STATUS_MAPPED_ALIGNMENT:
		return "{Mapped View Alignment Incorrect} An attempt was made to map a view of a file, but either the specified base address or the offset into the file were not aligned on the proper allocation granularity."
	case STATUS_IMAGE_CHECKSUM_MISMATCH:
		return "{Bad Image Checksum} The image %hs is possibly corrupt. The header checksum does not match the computed checksum."
	case STATUS_LOST_WRITEBEHIND_DATA:
		return "{Delayed Write Failed} Windows was unable to save all the data for the file %hs. The data has been lost. This error may be caused by a failure of your computer hardware or network connection. Try to save this file elsewhere."
	case STATUS_CLIENT_SERVER_PARAMETERS_INVALID:
		return "The parameters passed to the server in the client/server shared memory window were invalid. Too much data may have been put in the shared memory window."
	case STATUS_PASSWORD_MUST_CHANGE:
		return "The user password must be changed before logging on the first time."
	case STATUS_NOT_FOUND:
		return "The object was not found."
	case STATUS_NOT_TINY_STREAM:
		return "The stream is not a tiny stream."
	case STATUS_RECOVERY_FAILURE:
		return "A transaction recovery failed."
	case STATUS_STACK_OVERFLOW_READ:
		return "The request must be handled by the stack overflow code."
	case STATUS_FAIL_CHECK:
		return "A consistency check failed."
	case STATUS_DUPLICATE_OBJECTID:
		return "The attempt to insert the ID in the index failed because the ID is already in the index."
	case STATUS_OBJECTID_EXISTS:
		return "The attempt to set the object ID failed because the object already has an ID."
	case STATUS_CONVERT_TO_LARGE:
		return "Internal OFS status codes indicating how an allocation operation is handled. Either it is retried after the containing oNode is moved or the extent stream is converted to a large stream."
	case STATUS_RETRY:
		return "The request needs to be retried."
	case STATUS_FOUND_OUT_OF_SCOPE:
		return "The attempt to find the object found an object on the volume that matches by ID; however, it is out of the scope of the handle that is used for the operation."
	case STATUS_ALLOCATE_BUCKET:
		return "The bucket array must be grown. Retry the transaction after doing so."
	case STATUS_PROPSET_NOT_FOUND:
		return "The specified property set does not exist on the object."
	case STATUS_MARSHALL_OVERFLOW:
		return "The user/kernel marshaling buffer has overflowed."
	case STATUS_INVALID_VARIANT:
		return "The supplied variant structure contains invalid data."
	case STATUS_DOMAIN_CONTROLLER_NOT_FOUND:
		return "A domain controller for this domain was not found."
	case STATUS_ACCOUNT_LOCKED_OUT:
		return "The user account has been automatically locked because too many invalid logon attempts or password change attempts have been requested."
	case STATUS_HANDLE_NOT_CLOSABLE:
		return "NtClose was called on a handle that was protected from close via NtSetInformationObject."
	case STATUS_CONNECTION_REFUSED:
		return "The transport-connection attempt was refused by the remote system."
	case STATUS_GRACEFUL_DISCONNECT:
		return "The transport connection was gracefully closed."
	case STATUS_ADDRESS_ALREADY_ASSOCIATED:
		return "The transport endpoint already has an address associated with it."
	case STATUS_ADDRESS_NOT_ASSOCIATED:
		return "An address has not yet been associated with the transport endpoint."
	case STATUS_CONNECTION_INVALID:
		return "An operation was attempted on a nonexistent transport connection."
	case STATUS_CONNECTION_ACTIVE:
		return "An invalid operation was attempted on an active transport connection."
	case STATUS_NETWORK_UNREACHABLE:
		return "The remote network is not reachable by the transport."
	case STATUS_HOST_UNREACHABLE:
		return "The remote system is not reachable by the transport."
	case STATUS_PROTOCOL_UNREACHABLE:
		return "The remote system does not support the transport protocol."
	case STATUS_PORT_UNREACHABLE:
		return "No service is operating at the destination port of the transport on the remote system."
	case STATUS_REQUEST_ABORTED:
		return "The request was aborted."
	case STATUS_CONNECTION_ABORTED:
		return "The transport connection was aborted by the local system."
	case STATUS_BAD_COMPRESSION_BUFFER:
		return "The specified buffer contains ill-formed data."
	case STATUS_USER_MAPPED_FILE:
		return "The requested operation cannot be performed on a file with a user mapped section open."
	case STATUS_AUDIT_FAILED:
		return "{Audit Failed} An attempt to generate a security audit failed."
	case STATUS_TIMER_RESOLUTION_NOT_SET:
		return "The timer resolution was not previously set by the current process."
	case STATUS_CONNECTION_COUNT_LIMIT:
		return "A connection to the server could not be made because the limit on the number of concurrent connections for this account has been reached."
	case STATUS_LOGIN_TIME_RESTRICTION:
		return "Attempting to log on during an unauthorized time of day for this account."
	case STATUS_LOGIN_WKSTA_RESTRICTION:
		return "The account is not authorized to log on from this station."
	case STATUS_IMAGE_MP_UP_MISMATCH:
		return "{UP/MP Image Mismatch} The image %hs has been modified for use on a uniprocessor system, but you are running it on a multiprocessor machine. Reinstall the image file."
	case STATUS_INSUFFICIENT_LOGON_INFO:
		return "There is insufficient account information to log you on."
	case STATUS_BAD_DLL_ENTRYPOINT:
		return "{Invalid DLL Entrypoint} The dynamic link library %hs is not written correctly. The stack pointer has been left in an inconsistent state. The entry point should be declared as WINAPI or STDCALL. Select YES to fail the DLL load. Select NO to continue execution. Selecting NO may cause the application to operate incorrectly."
	case STATUS_BAD_SERVICE_ENTRYPOINT:
		return "{Invalid Service Callback Entrypoint} The %hs service is not written correctly. The stack pointer has been left in an inconsistent state. The callback entry point should be declared as WINAPI or STDCALL. Selecting OK will cause the service to continue operation. However, the service process may operate incorrectly."
	case STATUS_LPC_REPLY_LOST:
		return "The server received the messages but did not send a reply."
	case STATUS_IP_ADDRESS_CONFLICT1:
		return "There is an IP address conflict with another system on the network."
	case STATUS_IP_ADDRESS_CONFLICT2:
		return "There is an IP address conflict with another system on the network."
	case STATUS_REGISTRY_QUOTA_LIMIT:
		return "{Low On Registry Space} The system has reached the maximum size that is allowed for the system part of the registry. Additional storage requests will be ignored."
	case STATUS_PATH_NOT_COVERED:
		return "The contacted server does not support the indicated part of the DFS namespace."
	case STATUS_NO_CALLBACK_ACTIVE:
		return "A callback return system service cannot be executed when no callback is active."
	case STATUS_LICENSE_QUOTA_EXCEEDED:
		return "The service being accessed is licensed for a particular number of connections. No more connections can be made to the service at this time because the service has already accepted the maximum number of connections."
	case STATUS_PWD_TOO_SHORT:
		return "The password provided is too short to meet the policy of your user account. Choose a longer password."
	case STATUS_PWD_TOO_RECENT:
		return "The policy of your user account does not allow you to change passwords too frequently. This is done to prevent users from changing back to a familiar, but potentially discovered, password. If you feel your password has been compromised, contact your administrator immediately to have a new one assigned."
	case STATUS_PWD_HISTORY_CONFLICT:
		return "You have attempted to change your password to one that you have used in the past. The policy of your user account does not allow this. Select a password that you have not previously used."
	case STATUS_PLUGPLAY_NO_DEVICE:
		return "You have attempted to load a legacy device driver while its device instance had been disabled."
	case STATUS_UNSUPPORTED_COMPRESSION:
		return "The specified compression format is unsupported."
	case STATUS_INVALID_HW_PROFILE:
		return "The specified hardware profile configuration is invalid."
	case STATUS_INVALID_PLUGPLAY_DEVICE_PATH:
		return "The specified Plug and Play registry device path is invalid."
	case STATUS_DRIVER_ORDINAL_NOT_FOUND:
		return "{Driver Entry Point Not Found} The %hs device driver could not locate the ordinal %ld in driver %hs."
	case STATUS_DRIVER_ENTRYPOINT_NOT_FOUND:
		return "{Driver Entry Point Not Found} The %hs device driver could not locate the entry point %hs in driver %hs."
	case STATUS_RESOURCE_NOT_OWNED:
		return "{Application Error} The application attempted to release a resource it did not own. Click OK to terminate the application."
	case STATUS_TOO_MANY_LINKS:
		return "An attempt was made to create more links on a file than the file system supports."
	case STATUS_QUOTA_LIST_INCONSISTENT:
		return "The specified quota list is internally inconsistent with its descriptor."
	case STATUS_FILE_IS_OFFLINE:
		return "The specified file has been relocated to offline storage."
	case STATUS_EVALUATION_EXPIRATION:
		return "{Windows Evaluation Notification} The evaluation period for this installation of Windows has expired. This system will shutdown in 1 hour. To restore access to this installation of Windows, upgrade this installation by using a licensed distribution of this product."
	case STATUS_ILLEGAL_DLL_RELOCATION:
		return "{Illegal System DLL Relocation} The system DLL %hs was relocated in memory. The application will not run properly. The relocation occurred because the DLL %hs occupied an address range that is reserved for Windows system DLLs. The vendor supplying the DLL should be contacted for a new DLL."
	case STATUS_LICENSE_VIOLATION:
		return "{License Violation} The system has detected tampering with your registered product type. This is a violation of your software license. Tampering with the product type is not permitted."
	case STATUS_DLL_INIT_FAILED_LOGOFF:
		return "{DLL Initialization Failed} The application failed to initialize because the window station is shutting down."
	case STATUS_DRIVER_UNABLE_TO_LOAD:
		return "{Unable to Load Device Driver} %hs device driver could not be loaded. Error Status was 0x%x."
	case STATUS_DFS_UNAVAILABLE:
		return "DFS is unavailable on the contacted server."
	case STATUS_VOLUME_DISMOUNTED:
		return "An operation was attempted to a volume after it was dismounted."
	case STATUS_WX86_INTERNAL_ERROR:
		return "An internal error occurred in the Win32 x86 emulation subsystem."
	case STATUS_WX86_FLOAT_STACK_CHECK:
		return "Win32 x86 emulation subsystem floating-point stack check."
	case STATUS_VALIDATE_CONTINUE:
		return "The validation process needs to continue on to the next step."
	case STATUS_NO_MATCH:
		return "There was no match for the specified key in the index."
	case STATUS_NO_MORE_MATCHES:
		return "There are no more matches for the current index enumeration."
	case STATUS_NOT_A_REPARSE_POINT:
		return "The NTFS file or directory is not a reparse point."
	case STATUS_IO_REPARSE_TAG_INVALID:
		return "The Windows I/O reparse tag passed for the NTFS reparse point is invalid."
	case STATUS_IO_REPARSE_TAG_MISMATCH:
		return "The Windows I/O reparse tag does not match the one that is in the NTFS reparse point."
	case STATUS_IO_REPARSE_DATA_INVALID:
		return "The user data passed for the NTFS reparse point is invalid."
	case STATUS_IO_REPARSE_TAG_NOT_HANDLED:
		return "The layered file system driver for this I/O tag did not handle it when needed."
	case STATUS_REPARSE_POINT_NOT_RESOLVED:
		return "The NTFS symbolic link could not be resolved even though the initial file name is valid."
	case STATUS_DIRECTORY_IS_A_REPARSE_POINT:
		return "The NTFS directory is a reparse point."
	case STATUS_RANGE_LIST_CONFLICT:
		return "The range could not be added to the range list because of a conflict."
	case STATUS_SOURCE_ELEMENT_EMPTY:
		return "The specified medium changer source element contains no media."
	case STATUS_DESTINATION_ELEMENT_FULL:
		return "The specified medium changer destination element already contains media."
	case STATUS_ILLEGAL_ELEMENT_ADDRESS:
		return "The specified medium changer element does not exist."
	case STATUS_MAGAZINE_NOT_PRESENT:
		return "The specified element is contained in a magazine that is no longer present."
	case STATUS_REINITIALIZATION_NEEDED:
		return "The device requires re-initialization due to hardware errors."
	case STATUS_ENCRYPTION_FAILED:
		return "The file encryption attempt failed."
	case STATUS_DECRYPTION_FAILED:
		return "The file decryption attempt failed."
	case STATUS_RANGE_NOT_FOUND:
		return "The specified range could not be found in the range list."
	case STATUS_NO_RECOVERY_POLICY:
		return "There is no encryption recovery policy configured for this system."
	case STATUS_NO_EFS:
		return "The required encryption driver is not loaded for this system."
	case STATUS_WRONG_EFS:
		return "The file was encrypted with a different encryption driver than is currently loaded."
	case STATUS_NO_USER_KEYS:
		return "There are no EFS keys defined for the user."
	case STATUS_FILE_NOT_ENCRYPTED:
		return "The specified file is not encrypted."
	case STATUS_NOT_EXPORT_FORMAT:
		return "The specified file is not in the defined EFS export format."
	case STATUS_FILE_ENCRYPTED:
		return "The specified file is encrypted and the user does not have the ability to decrypt it."
	case STATUS_WMI_GUID_NOT_FOUND:
		return "The GUID passed was not recognized as valid by a WMI data provider."
	case STATUS_WMI_INSTANCE_NOT_FOUND:
		return "The instance name passed was not recognized as valid by a WMI data provider."
	case STATUS_WMI_ITEMID_NOT_FOUND:
		return "The data item ID passed was not recognized as valid by a WMI data provider."
	case STATUS_WMI_TRY_AGAIN:
		return "The WMI request could not be completed and should be retried."
	case STATUS_SHARED_POLICY:
		return "The policy object is shared and can only be modified at the root."
	case STATUS_POLICY_OBJECT_NOT_FOUND:
		return "The policy object does not exist when it should."
	case STATUS_POLICY_ONLY_IN_DS:
		return "The requested policy information only lives in the Ds."
	case STATUS_VOLUME_NOT_UPGRADED:
		return "The volume must be upgraded to enable this feature."
	case STATUS_REMOTE_STORAGE_NOT_ACTIVE:
		return "The remote storage service is not operational at this time."
	case STATUS_REMOTE_STORAGE_MEDIA_ERROR:
		return "The remote storage service encountered a media error."
	case STATUS_NO_TRACKING_SERVICE:
		return "The tracking (workstation) service is not running."
	case STATUS_SERVER_SID_MISMATCH:
		return "The server process is running under a SID that is different from the SID that is required by client."
	case STATUS_DS_NO_ATTRIBUTE_OR_VALUE:
		return "The specified directory service attribute or value does not exist."
	case STATUS_DS_INVALID_ATTRIBUTE_SYNTAX:
		return "The attribute syntax specified to the directory service is invalid."
	case STATUS_DS_ATTRIBUTE_TYPE_UNDEFINED:
		return "The attribute type specified to the directory service is not defined."
	case STATUS_DS_ATTRIBUTE_OR_VALUE_EXISTS:
		return "The specified directory service attribute or value already exists."
	case STATUS_DS_BUSY:
		return "The directory service is busy."
	case STATUS_DS_UNAVAILABLE:
		return "The directory service is unavailable."
	case STATUS_DS_NO_RIDS_ALLOCATED:
		return "The directory service was unable to allocate a relative identifier."
	case STATUS_DS_NO_MORE_RIDS:
		return "The directory service has exhausted the pool of relative identifiers."
	case STATUS_DS_INCORRECT_ROLE_OWNER:
		return "The requested operation could not be performed because the directory service is not the master for that type of operation."
	case STATUS_DS_RIDMGR_INIT_ERROR:
		return "The directory service was unable to initialize the subsystem that allocates relative identifiers."
	case STATUS_DS_OBJ_CLASS_VIOLATION:
		return "The requested operation did not satisfy one or more constraints that are associated with the class of the object."
	case STATUS_DS_CANT_ON_NON_LEAF:
		return "The directory service can perform the requested operation only on a leaf object."
	case STATUS_DS_CANT_ON_RDN:
		return "The directory service cannot perform the requested operation on the Relatively Defined Name (RDN) attribute of an object."
	case STATUS_DS_CANT_MOD_OBJ_CLASS:
		return "The directory service detected an attempt to modify the object class of an object."
	case STATUS_DS_CROSS_DOM_MOVE_FAILED:
		return "An error occurred while performing a cross domain move operation."
	case STATUS_DS_GC_NOT_AVAILABLE:
		return "Unable to contact the global catalog server."
	case STATUS_DIRECTORY_SERVICE_REQUIRED:
		return "The requested operation requires a directory service, and none was available."
	case STATUS_REPARSE_ATTRIBUTE_CONFLICT:
		return "The reparse attribute cannot be set because it is incompatible with an existing attribute."
	case STATUS_CANT_ENABLE_DENY_ONLY:
		return "A group marked \"use for deny only\" cannot be enabled."
	case STATUS_FLOAT_MULTIPLE_FAULTS:
		return "{EXCEPTION} Multiple floating-point faults."
	case STATUS_FLOAT_MULTIPLE_TRAPS:
		return "{EXCEPTION} Multiple floating-point traps."
	case STATUS_DEVICE_REMOVED:
		return "The device has been removed."
	case STATUS_JOURNAL_DELETE_IN_PROGRESS:
		return "The volume change journal is being deleted."
	case STATUS_JOURNAL_NOT_ACTIVE:
		return "The volume change journal is not active."
	case STATUS_NOINTERFACE:
		return "The requested interface is not supported."
	case STATUS_DS_ADMIN_LIMIT_EXCEEDED:
		return "A directory service resource limit has been exceeded."
	case STATUS_DRIVER_FAILED_SLEEP:
		return "{System Standby Failed} The driver %hs does not support standby mode. Updating this driver may allow the system to go to standby mode."
	case STATUS_MUTUAL_AUTHENTICATION_FAILED:
		return "Mutual Authentication failed. The server password is out of date at the domain controller."
	case STATUS_CORRUPT_SYSTEM_FILE:
		return "The system file %1 has become corrupt and has been replaced."
	case STATUS_DATATYPE_MISALIGNMENT_ERROR:
		return "{EXCEPTION} Alignment Error A data type misalignment error was detected in a load or store instruction."
	case STATUS_WMI_READ_ONLY:
		return "The WMI data item or data block is read-only."
	case STATUS_WMI_SET_FAILURE:
		return "The WMI data item or data block could not be changed."
	case STATUS_COMMITMENT_MINIMUM:
		return "{Virtual Memory Minimum Too Low} Your system is low on virtual memory. Windows is increasing the size of your virtual memory paging file. During this process, memory requests for some applications may be denied. For more information, see Help."
	case STATUS_REG_NAT_CONSUMPTION:
		return "{EXCEPTION} Register NaT consumption faults. A NaT value is consumed on a non-speculative instruction."
	case STATUS_TRANSPORT_FULL:
		return "The transport element of the medium changer contains media, which is causing the operation to fail."
	case STATUS_DS_SAM_INIT_FAILURE:
		return "Security Accounts Manager initialization failed because of the following error: %hs Error Status: 0x%x. Click OK to shut down this system and restart in Directory Services Restore Mode. Check the event log for more detailed information."
	case STATUS_ONLY_IF_CONNECTED:
		return "This operation is supported only when you are connected to the server."
	case STATUS_DS_SENSITIVE_GROUP_VIOLATION:
		return "Only an administrator can modify the membership list of an administrative group."
	case STATUS_PNP_RESTART_ENUMERATION:
		return "A device was removed so enumeration must be restarted."
	case STATUS_JOURNAL_ENTRY_DELETED:
		return "The journal entry has been deleted from the journal."
	case STATUS_DS_CANT_MOD_PRIMARYGROUPID:
		return "Cannot change the primary group ID of a domain controller account."
	case STATUS_SYSTEM_IMAGE_BAD_SIGNATURE:
		return "{Fatal System Error} The system image %s is not properly signed. The file has been replaced with the signed file. The system has been shut down."
	case STATUS_PNP_REBOOT_REQUIRED:
		return "The device will not start without a reboot."
	case STATUS_POWER_STATE_INVALID:
		return "The power state of the current device cannot support this request."
	case STATUS_DS_INVALID_GROUP_TYPE:
		return "The specified group type is invalid."
	case STATUS_DS_NO_NEST_GLOBALGROUP_IN_MIXEDDOMAIN:
		return "In a mixed domain, no nesting of a global group if the group is security enabled."
	case STATUS_DS_NO_NEST_LOCALGROUP_IN_MIXEDDOMAIN:
		return "In a mixed domain, cannot nest local groups with other local groups, if the group is security enabled."
	case STATUS_DS_GLOBAL_CANT_HAVE_LOCAL_MEMBER:
		return "A global group cannot have a local group as a member."
	case STATUS_DS_GLOBAL_CANT_HAVE_UNIVERSAL_MEMBER:
		return "A global group cannot have a universal group as a member."
	case STATUS_DS_UNIVERSAL_CANT_HAVE_LOCAL_MEMBER:
		return "A universal group cannot have a local group as a member."
	case STATUS_DS_GLOBAL_CANT_HAVE_CROSSDOMAIN_MEMBER:
		return "A global group cannot have a cross-domain member."
	case STATUS_DS_LOCAL_CANT_HAVE_CROSSDOMAIN_LOCAL_MEMBER:
		return "A local group cannot have another cross-domain local group as a member."
	case STATUS_DS_HAVE_PRIMARY_MEMBERS:
		return "Cannot change to a security-disabled group because primary members are in this group."
	case STATUS_WMI_NOT_SUPPORTED:
		return "The WMI operation is not supported by the data block or method."
	case STATUS_INSUFFICIENT_POWER:
		return "There is not enough power to complete the requested operation."
	case STATUS_SAM_NEED_BOOTKEY_PASSWORD:
		return "The Security Accounts Manager needs to get the boot password."
	case STATUS_SAM_NEED_BOOTKEY_FLOPPY:
		return "The Security Accounts Manager needs to get the boot key from the floppy disk."
	case STATUS_DS_CANT_START:
		return "The directory service cannot start."
	case STATUS_DS_INIT_FAILURE:
		return "The directory service could not start because of the following error: %hs Error Status: 0x%x. Click OK to shut down this system and restart in Directory Services Restore Mode. Check the event log for more detailed information."
	case STATUS_SAM_INIT_FAILURE:
		return "The Security Accounts Manager initialization failed because of the following error: %hs Error Status: 0x%x. Click OK to shut down this system and restart in Safe Mode. Check the event log for more detailed information."
	case STATUS_DS_GC_REQUIRED:
		return "The requested operation can be performed only on a global catalog server."
	case STATUS_DS_LOCAL_MEMBER_OF_LOCAL_ONLY:
		return "A local group can only be a member of other local groups in the same domain."
	case STATUS_DS_NO_FPO_IN_UNIVERSAL_GROUPS:
		return "Foreign security principals cannot be members of universal groups."
	case STATUS_DS_MACHINE_ACCOUNT_QUOTA_EXCEEDED:
		return "Your computer could not be joined to the domain. You have exceeded the maximum number of computer accounts you are allowed to create in this domain. Contact your system administrator to have this limit reset or increased."
	case STATUS_CURRENT_DOMAIN_NOT_ALLOWED:
		return "This operation cannot be performed on the current domain."
	case STATUS_CANNOT_MAKE:
		return "The directory or file cannot be created."
	case STATUS_SYSTEM_SHUTDOWN:
		return "The system is in the process of shutting down."
	case STATUS_DS_INIT_FAILURE_CONSOLE:
		return "Directory Services could not start because of the following error: %hs Error Status: 0x%x. Click OK to shut down the system. You can use the recovery console to diagnose the system further."
	case STATUS_DS_SAM_INIT_FAILURE_CONSOLE:
		return "Security Accounts Manager initialization failed because of the following error: %hs Error Status: 0x%x. Click OK to shut down the system. You can use the recovery console to diagnose the system further."
	case STATUS_UNFINISHED_CONTEXT_DELETED:
		return "A security context was deleted before the context was completed. This is considered a logon failure."
	case STATUS_NO_TGT_REPLY:
		return "The client is trying to negotiate a context and the server requires user-to-user but did not send a TGT reply."
	case STATUS_OBJECTID_NOT_FOUND:
		return "An object ID was not found in the file."
	case STATUS_NO_IP_ADDRESSES:
		return "Unable to accomplish the requested task because the local machine does not have any IP addresses."
	case STATUS_WRONG_CREDENTIAL_HANDLE:
		return "The supplied credential handle does not match the credential that is associated with the security context."
	case STATUS_CRYPTO_SYSTEM_INVALID:
		return "The crypto system or checksum function is invalid because a required function is unavailable."
	case STATUS_MAX_REFERRALS_EXCEEDED:
		return "The number of maximum ticket referrals has been exceeded."
	case STATUS_MUST_BE_KDC:
		return "The local machine must be a Kerberos KDC (domain controller) and it is not."
	case STATUS_STRONG_CRYPTO_NOT_SUPPORTED:
		return "The other end of the security negotiation requires strong crypto but it is not supported on the local machine."
	case STATUS_TOO_MANY_PRINCIPALS:
		return "The KDC reply contained more than one principal name."
	case STATUS_NO_PA_DATA:
		return "Expected to find PA data for a hint of what etype to use, but it was not found."
	case STATUS_PKINIT_NAME_MISMATCH:
		return "The client certificate does not contain a valid UPN, or does not match the client name in the logon request. Contact your administrator."
	case STATUS_SMARTCARD_LOGON_REQUIRED:
		return "Smart card logon is required and was not used."
	case STATUS_KDC_INVALID_REQUEST:
		return "An invalid request was sent to the KDC."
	case STATUS_KDC_UNABLE_TO_REFER:
		return "The KDC was unable to generate a referral for the service requested."
	case STATUS_KDC_UNKNOWN_ETYPE:
		return "The encryption type requested is not supported by the KDC."
	case STATUS_SHUTDOWN_IN_PROGRESS:
		return "A system shutdown is in progress."
	case STATUS_SERVER_SHUTDOWN_IN_PROGRESS:
		return "The server machine is shutting down."
	case STATUS_NOT_SUPPORTED_ON_SBS:
		return "This operation is not supported on a computer running Windows Server 2003 operating system for Small Business Server."
	case STATUS_WMI_GUID_DISCONNECTED:
		return "The WMI GUID is no longer available."
	case STATUS_WMI_ALREADY_DISABLED:
		return "Collection or events for the WMI GUID is already disabled."
	case STATUS_WMI_ALREADY_ENABLED:
		return "Collection or events for the WMI GUID is already enabled."
	case STATUS_MFT_TOO_FRAGMENTED:
		return "The master file table on the volume is too fragmented to complete this operation."
	case STATUS_COPY_PROTECTION_FAILURE:
		return "Copy protection failure."
	case STATUS_CSS_AUTHENTICATION_FAILURE:
		return "Copy protection error—DVD CSS Authentication failed."
	case STATUS_CSS_KEY_NOT_PRESENT:
		return "Copy protection error—The specified sector does not contain a valid key."
	case STATUS_CSS_KEY_NOT_ESTABLISHED:
		return "Copy protection error—DVD session key not established."
	case STATUS_CSS_SCRAMBLED_SECTOR:
		return "Copy protection error—The read failed because the sector is encrypted."
	case STATUS_CSS_REGION_MISMATCH:
		return "Copy protection error—The region of the specified DVD does not correspond to the region setting of the drive."
	case STATUS_CSS_RESETS_EXHAUSTED:
		return "Copy protection error—The region setting of the drive may be permanent."
	case STATUS_PKINIT_FAILURE:
		return "The Kerberos protocol encountered an error while validating the KDC certificate during smart card logon. There is more information in the system event log."
	case STATUS_SMARTCARD_SUBSYSTEM_FAILURE:
		return "The Kerberos protocol encountered an error while attempting to use the smart card subsystem."
	case STATUS_NO_KERB_KEY:
		return "The target server does not have acceptable Kerberos credentials."
	case STATUS_HOST_DOWN:
		return "The transport determined that the remote system is down."
	case STATUS_UNSUPPORTED_PREAUTH:
		return "An unsupported pre-authentication mechanism was presented to the Kerberos package."
	case STATUS_EFS_ALG_BLOB_TOO_BIG:
		return "The encryption algorithm that is used on the source file needs a bigger key buffer than the one that is used on the destination file."
	case STATUS_PORT_NOT_SET:
		return "An attempt to remove a processes DebugPort was made, but a port was not already associated with the process."
	case STATUS_DEBUGGER_INACTIVE:
		return "An attempt to do an operation on a debug port failed because the port is in the process of being deleted."
	case STATUS_DS_VERSION_CHECK_FAILURE:
		return "This version of Windows is not compatible with the behavior version of the directory forest, domain, or domain controller."
	case STATUS_AUDITING_DISABLED:
		return "The specified event is currently not being audited."
	case STATUS_PRENT4_MACHINE_ACCOUNT:
		return "The machine account was created prior to Windows NT 4.0 operating system. The account needs to be recreated."
	case STATUS_DS_AG_CANT_HAVE_UNIVERSAL_MEMBER:
		return "An account group cannot have a universal group as a member."
	case STATUS_INVALID_IMAGE_WIN_32:
		return "The specified image file did not have the correct format; it appears to be a 32-bit Windows image."
	case STATUS_INVALID_IMAGE_WIN_64:
		return "The specified image file did not have the correct format; it appears to be a 64-bit Windows image."
	case STATUS_BAD_BINDINGS:
		return "The client's supplied SSPI channel bindings were incorrect."
	case STATUS_NETWORK_SESSION_EXPIRED:
		return "The client session has expired; so the client must re-authenticate to continue accessing the remote resources."
	case STATUS_APPHELP_BLOCK:
		return "The AppHelp dialog box canceled; thus preventing the application from starting."
	case STATUS_ALL_SIDS_FILTERED:
		return "The SID filtering operation removed all SIDs."
	case STATUS_NOT_SAFE_MODE_DRIVER:
		return "The driver was not loaded because the system is starting in safe mode."
	case STATUS_ACCESS_DISABLED_BY_POLICY_DEFAULT:
		return "Access to %1 has been restricted by your Administrator by the default software restriction policy level."
	case STATUS_ACCESS_DISABLED_BY_POLICY_PATH:
		return "Access to %1 has been restricted by your Administrator by location with policy rule %2 placed on path %3."
	case STATUS_ACCESS_DISABLED_BY_POLICY_PUBLISHER:
		return "Access to %1 has been restricted by your Administrator by software publisher policy."
	case STATUS_ACCESS_DISABLED_BY_POLICY_OTHER:
		return "Access to %1 has been restricted by your Administrator by policy rule %2."
	case STATUS_FAILED_DRIVER_ENTRY:
		return "The driver was not loaded because it failed its initialization call."
	case STATUS_DEVICE_ENUMERATION_ERROR:
		return "The device encountered an error while applying power or reading the device configuration. This may be caused by a failure of your hardware or by a poor connection."
	case STATUS_MOUNT_POINT_NOT_RESOLVED:
		return "The create operation failed because the name contained at least one mount point that resolves to a volume to which the specified device object is not attached."
	case STATUS_INVALID_DEVICE_OBJECT_PARAMETER:
		return "The device object parameter is either not a valid device object or is not attached to the volume that is specified by the file name."
	case STATUS_MCA_OCCURED:
		return "A machine check error has occurred. Check the system event log for additional information."
	case STATUS_DRIVER_BLOCKED_CRITICAL:
		return "Driver %2 has been blocked from loading."
	case STATUS_DRIVER_BLOCKED:
		return "Driver %2 has been blocked from loading."
	case STATUS_DRIVER_DATABASE_ERROR:
		return "There was error [%2] processing the driver database."
	case STATUS_SYSTEM_HIVE_TOO_LARGE:
		return "System hive size has exceeded its limit."
	case STATUS_INVALID_IMPORT_OF_NON_DLL:
		return "A dynamic link library (DLL) referenced a module that was neither a DLL nor the process's executable image."
	case STATUS_NO_SECRETS:
		return "The local account store does not contain secret material for the specified account."
	case STATUS_ACCESS_DISABLED_NO_SAFER_UI_BY_POLICY:
		return "Access to %1 has been restricted by your Administrator by policy rule %2."
	case STATUS_FAILED_STACK_SWITCH:
		return "The system was not able to allocate enough memory to perform a stack switch."
	case STATUS_HEAP_CORRUPTION:
		return "A heap has been corrupted."
	case STATUS_SMARTCARD_WRONG_PIN:
		return "An incorrect PIN was presented to the smart card."
	case STATUS_SMARTCARD_CARD_BLOCKED:
		return "The smart card is blocked."
	case STATUS_SMARTCARD_CARD_NOT_AUTHENTICATED:
		return "No PIN was presented to the smart card."
	case STATUS_SMARTCARD_NO_CARD:
		return "No smart card is available."
	case STATUS_SMARTCARD_NO_KEY_CONTAINER:
		return "The requested key container does not exist on the smart card."
	case STATUS_SMARTCARD_NO_CERTIFICATE:
		return "The requested certificate does not exist on the smart card."
	case STATUS_SMARTCARD_NO_KEYSET:
		return "The requested keyset does not exist."
	case STATUS_SMARTCARD_IO_ERROR:
		return "A communication error with the smart card has been detected."
	case STATUS_DOWNGRADE_DETECTED:
		return "The system detected a possible attempt to compromise security. Ensure that you can contact the server that authenticated you."
	case STATUS_SMARTCARD_CERT_REVOKED:
		return "The smart card certificate used for authentication has been revoked. Contact your system administrator. There may be additional information in the event log."
	case STATUS_ISSUING_CA_UNTRUSTED:
		return "An untrusted certificate authority was detected while processing the smart card certificate that is used for authentication. Contact your system administrator."
	case STATUS_REVOCATION_OFFLINE_C:
		return "The revocation status of the smart card certificate that is used for authentication could not be determined. Contact your system administrator."
	case STATUS_PKINIT_CLIENT_FAILURE:
		return "The smart card certificate used for authentication was not trusted. Contact your system administrator."
	case STATUS_SMARTCARD_CERT_EXPIRED:
		return "The smart card certificate used for authentication has expired. Contact your system administrator."
	case STATUS_DRIVER_FAILED_PRIOR_UNLOAD:
		return "The driver could not be loaded because a previous version of the driver is still in memory."
	case STATUS_SMARTCARD_SILENT_CONTEXT:
		return "The smart card provider could not perform the action because the context was acquired as silent."
	case STATUS_PER_USER_TRUST_QUOTA_EXCEEDED:
		return "The delegated trust creation quota of the current user has been exceeded."
	case STATUS_ALL_USER_TRUST_QUOTA_EXCEEDED:
		return "The total delegated trust creation quota has been exceeded."
	case STATUS_USER_DELETE_TRUST_QUOTA_EXCEEDED:
		return "The delegated trust deletion quota of the current user has been exceeded."
	case STATUS_DS_NAME_NOT_UNIQUE:
		return "The requested name already exists as a unique identifier."
	case STATUS_DS_DUPLICATE_ID_FOUND:
		return "The requested object has a non-unique identifier and cannot be retrieved."
	case STATUS_DS_GROUP_CONVERSION_ERROR:
		return "The group cannot be converted due to attribute restrictions on the requested group type."
	case STATUS_VOLSNAP_PREPARE_HIBERNATE:
		return "{Volume Shadow Copy Service} Wait while the Volume Shadow Copy Service prepares volume %hs for hibernation."
	case STATUS_USER2USER_REQUIRED:
		return "Kerberos sub-protocol User2User is required."
	case STATUS_STACK_BUFFER_OVERRUN:
		return "The system detected an overrun of a stack-based buffer in this application. This overrun could potentially allow a malicious user to gain control of this application."
	case STATUS_NO_S4U_PROT_SUPPORT:
		return "The Kerberos subsystem encountered an error. A service for user protocol request was made against a domain controller which does not support service for user."
	case STATUS_CROSSREALM_DELEGATION_FAILURE:
		return "An attempt was made by this server to make a Kerberos constrained delegation request for a target that is outside the server realm. This action is not supported and the resulting error indicates a misconfiguration on the allowed-to-delegate-to list for this server. Contact your administrator."
	case STATUS_REVOCATION_OFFLINE_KDC:
		return "The revocation status of the domain controller certificate used for smart card authentication could not be determined. There is additional information in the system event log. Contact your system administrator."
	case STATUS_ISSUING_CA_UNTRUSTED_KDC:
		return "An untrusted certificate authority was detected while processing the domain controller certificate used for authentication. There is additional information in the system event log. Contact your system administrator."
	case STATUS_KDC_CERT_EXPIRED:
		return "The domain controller certificate used for smart card logon has expired. Contact your system administrator with the contents of your system event log."
	case STATUS_KDC_CERT_REVOKED:
		return "The domain controller certificate used for smart card logon has been revoked. Contact your system administrator with the contents of your system event log."
	case STATUS_PARAMETER_QUOTA_EXCEEDED:
		return "Data present in one of the parameters is more than the function can operate on."
	case STATUS_HIBERNATION_FAILURE:
		return "The system has failed to hibernate (The error code is %hs). Hibernation will be disabled until the system is restarted."
	case STATUS_DELAY_LOAD_FAILED:
		return "An attempt to delay-load a .dll or get a function address in a delay-loaded .dll failed."
	case STATUS_AUTHENTICATION_FIREWALL_FAILED:
		return "Logon Failure: The machine you are logging onto is protected by an authentication firewall. The specified account is not allowed to authenticate to the machine."
	case STATUS_VDM_DISALLOWED:
		return "%hs is a 16-bit application. You do not have permissions to execute 16-bit applications. Check your permissions with your system administrator."
	case STATUS_HUNG_DISPLAY_DRIVER_THREAD:
		return "{Display Driver Stopped Responding} The %hs display driver has stopped working normally. Save your work and reboot the system to restore full display functionality. The next time you reboot the machine a dialog will be displayed giving you a chance to report this failure to Microsoft."
	case STATUS_INSUFFICIENT_RESOURCE_FOR_SPECIFIED_SHARED_SECTION_SIZE:
		return "The Desktop heap encountered an error while allocating session memory. There is more information in the system event log."
	case STATUS_INVALID_CRUNTIME_PARAMETER:
		return "An invalid parameter was passed to a C runtime function."
	case STATUS_NTLM_BLOCKED:
		return "The authentication failed because NTLM was blocked."
	case STATUS_DS_SRC_SID_EXISTS_IN_FOREST:
		return "The source object's SID already exists in destination forest."
	case STATUS_DS_DOMAIN_NAME_EXISTS_IN_FOREST:
		return "The domain name of the trusted domain already exists in the forest."
	case STATUS_DS_FLAT_NAME_EXISTS_IN_FOREST:
		return "The flat name of the trusted domain already exists in the forest."
	case STATUS_INVALID_USER_PRINCIPAL_NAME:
		return "The User Principal Name (UPN) is invalid."
	case STATUS_ASSERTION_FAILURE:
		return "There has been an assertion failure."
	case STATUS_VERIFIER_STOP:
		return "Application verifier has found an error in the current process."
	case STATUS_CALLBACK_POP_STACK:
		return "A user mode unwind is in progress."
	case STATUS_INCOMPATIBLE_DRIVER_BLOCKED:
		return "%2 has been blocked from loading due to incompatibility with this system. Contact your software vendor for a compatible version of the driver."
	case STATUS_HIVE_UNLOADED:
		return "Illegal operation attempted on a registry key which has already been unloaded."
	case STATUS_COMPRESSION_DISABLED:
		return "Compression is disabled for this volume."
	case STATUS_FILE_SYSTEM_LIMITATION:
		return "The requested operation could not be completed due to a file system limitation."
	case STATUS_INVALID_IMAGE_HASH:
		return "The hash for image %hs cannot be found in the system catalogs. The image is likely corrupt or the victim of tampering."
	case STATUS_NOT_CAPABLE:
		return "The implementation is not capable of performing the request."
	case STATUS_REQUEST_OUT_OF_SEQUENCE:
		return "The requested operation is out of order with respect to other operations."
	case STATUS_IMPLEMENTATION_LIMIT:
		return "An operation attempted to exceed an implementation-defined limit."
	case STATUS_ELEVATION_REQUIRED:
		return "The requested operation requires elevation."
	case STATUS_NO_SECURITY_CONTEXT:
		return "The required security context does not exist."
	case STATUS_PKU2U_CERT_FAILURE:
		return "The PKU2U protocol encountered an error while attempting to utilize the associated certificates."
	case STATUS_BEYOND_VDL:
		return "The operation was attempted beyond the valid data length of the file."
	case STATUS_ENCOUNTERED_WRITE_IN_PROGRESS:
		return "The attempted write operation encountered a write already in progress for some portion of the range."
	case STATUS_PTE_CHANGED:
		return "The page fault mappings changed in the middle of processing a fault so the operation must be retried."
	case STATUS_PURGE_FAILED:
		return "The attempt to purge this file from memory failed to purge some or all the data from memory."
	case STATUS_CRED_REQUIRES_CONFIRMATION:
		return "The requested credential requires confirmation."
	case STATUS_CS_ENCRYPTION_INVALID_SERVER_RESPONSE:
		return "The remote server sent an invalid response for a file being opened with Client Side Encryption."
	case STATUS_CS_ENCRYPTION_UNSUPPORTED_SERVER:
		return "Client Side Encryption is not supported by the remote server even though it claims to support it."
	case STATUS_CS_ENCRYPTION_EXISTING_ENCRYPTED_FILE:
		return "File is encrypted and should be opened in Client Side Encryption mode."
	case STATUS_CS_ENCRYPTION_NEW_ENCRYPTED_FILE:
		return "A new encrypted file is being created and a $EFS needs to be provided."
	case STATUS_CS_ENCRYPTION_FILE_NOT_CSE:
		return "The SMB client requested a CSE FSCTL on a non-CSE file."
	case STATUS_INVALID_LABEL:
		return "Indicates a particular Security ID may not be assigned as the label of an object."
	case STATUS_DRIVER_PROCESS_TERMINATED:
		return "The process hosting the driver for this device has terminated."
	case STATUS_AMBIGUOUS_SYSTEM_DEVICE:
		return "The requested system device cannot be identified due to multiple indistinguishable devices potentially matching the identification criteria."
	case STATUS_SYSTEM_DEVICE_NOT_FOUND:
		return "The requested system device cannot be found."
	case STATUS_RESTART_BOOT_APPLICATION:
		return "This boot application must be restarted."
	case STATUS_INSUFFICIENT_NVRAM_RESOURCES:
		return "Insufficient NVRAM resources exist to complete the API.\u00a0 A reboot might be required."
	case STATUS_NO_RANGES_PROCESSED:
		return "No ranges for the specified operation were able to be processed."
	case STATUS_DEVICE_FEATURE_NOT_SUPPORTED:
		return "The storage device does not support Offload Write."
	case STATUS_DEVICE_UNREACHABLE:
		return "Data cannot be moved because the source device cannot communicate with the destination device."
	case STATUS_INVALID_TOKEN:
		return "The token representing the data is invalid or expired."
	case STATUS_SERVER_UNAVAILABLE:
		return "The file server is temporarily unavailable."
	case STATUS_INVALID_TASK_NAME:
		return "The specified task name is invalid."
	case STATUS_INVALID_TASK_INDEX:
		return "The specified task index is invalid."
	case STATUS_THREAD_ALREADY_IN_TASK:
		return "The specified thread is already joining a task."
	case STATUS_CALLBACK_BYPASS:
		return "A callback has requested to bypass native code."
	case STATUS_FAIL_FAST_EXCEPTION:
		return "A fail fast exception occurred. Exception handlers will not be invoked and the process will be terminated immediately."
	case STATUS_IMAGE_CERT_REVOKED:
		return "Windows cannot verify the digital signature for this file. The signing certificate for this file has been revoked."
	case STATUS_PORT_CLOSED:
		return "The ALPC port is closed."
	case STATUS_MESSAGE_LOST:
		return "The ALPC message requested is no longer available."
	case STATUS_INVALID_MESSAGE:
		return "The ALPC message supplied is invalid."
	case STATUS_REQUEST_CANCELED:
		return "The ALPC message has been canceled."
	case STATUS_RECURSIVE_DISPATCH:
		return "Invalid recursive dispatch attempt."
	case STATUS_LPC_RECEIVE_BUFFER_EXPECTED:
		return "No receive buffer has been supplied in a synchronous request."
	case STATUS_LPC_INVALID_CONNECTION_USAGE:
		return "The connection port is used in an invalid context."
	case STATUS_LPC_REQUESTS_NOT_ALLOWED:
		return "The ALPC port does not accept new request messages."
	case STATUS_RESOURCE_IN_USE:
		return "The resource requested is already in use."
	case STATUS_HARDWARE_MEMORY_ERROR:
		return "The hardware has reported an uncorrectable memory error."
	case STATUS_THREADPOOL_HANDLE_EXCEPTION:
		return "Status 0x%08x was returned, waiting on handle 0x%x for wait 0x%p, in waiter 0x%p."
	case STATUS_THREADPOOL_SET_EVENT_ON_COMPLETION_FAILED:
		return "After a callback to 0x%p(0x%p), a completion call to Set event(0x%p) failed with status 0x%08x."
	case STATUS_THREADPOOL_RELEASE_SEMAPHORE_ON_COMPLETION_FAILED:
		return "After a callback to 0x%p(0x%p), a completion call to ReleaseSemaphore(0x%p, %d) failed with status 0x%08x."
	case STATUS_THREADPOOL_RELEASE_MUTEX_ON_COMPLETION_FAILED:
		return "After a callback to 0x%p(0x%p), a completion call to ReleaseMutex(%p) failed with status 0x%08x."
	case STATUS_THREADPOOL_FREE_LIBRARY_ON_COMPLETION_FAILED:
		return "After a callback to 0x%p(0x%p), a completion call to FreeLibrary(%p) failed with status 0x%08x."
	case STATUS_THREADPOOL_RELEASED_DURING_OPERATION:
		return "The thread pool 0x%p was released while a thread was posting a callback to 0x%p(0x%p) to it."
	case STATUS_CALLBACK_RETURNED_WHILE_IMPERSONATING:
		return "A thread pool worker thread is impersonating a client, after a callback to 0x%p(0x%p). This is unexpected, indicating that the callback is missing a call to revert the impersonation."
	case STATUS_APC_RETURNED_WHILE_IMPERSONATING:
		return "A thread pool worker thread is impersonating a client, after executing an APC. This is unexpected, indicating that the APC is missing a call to revert the impersonation."
	case STATUS_PROCESS_IS_PROTECTED:
		return "Either the target process, or the target thread's containing process, is a protected process."
	case STATUS_MCA_EXCEPTION:
		return "A thread is getting dispatched with MCA EXCEPTION because of MCA."
	case STATUS_CERTIFICATE_MAPPING_NOT_UNIQUE:
		return "The client certificate account mapping is not unique."
	case STATUS_SYMLINK_CLASS_DISABLED:
		return "The symbolic link cannot be followed because its type is disabled."
	case STATUS_INVALID_IDN_NORMALIZATION:
		return "Indicates that the specified string is not valid for IDN normalization."
	case STATUS_NO_UNICODE_TRANSLATION:
		return "No mapping for the Unicode character exists in the target multi-byte code page."
	case STATUS_ALREADY_REGISTERED:
		return "The provided callback is already registered."
	case STATUS_CONTEXT_MISMATCH:
		return "The provided context did not match the target."
	case STATUS_PORT_ALREADY_HAS_COMPLETION_LIST:
		return "The specified port already has a completion list."
	case STATUS_CALLBACK_RETURNED_THREAD_PRIORITY:
		return "A threadpool worker thread entered a callback at thread base priority 0x%x and exited at priority 0x%x.This is unexpected, indicating that the callback missed restoring the priority."
	case STATUS_INVALID_THREAD:
		return "An invalid thread, handle %p, is specified for this operation. Possibly, a threadpool worker thread was specified."
	case STATUS_CALLBACK_RETURNED_TRANSACTION:
		return "A threadpool worker thread entered a callback, which left transaction state.This is unexpected, indicating that the callback missed clearing the transaction."
	case STATUS_CALLBACK_RETURNED_LDR_LOCK:
		return "A threadpool worker thread entered a callback, which left the loader lock held.This is unexpected, indicating that the callback missed releasing the lock."
	case STATUS_CALLBACK_RETURNED_LANG:
		return "A threadpool worker thread entered a callback, which left with preferred languages set.This is unexpected, indicating that the callback missed clearing them."
	case STATUS_CALLBACK_RETURNED_PRI_BACK:
		return "A threadpool worker thread entered a callback, which left with background priorities set.This is unexpected, indicating that the callback missed restoring the original priorities."
	case STATUS_DISK_REPAIR_DISABLED:
		return "The attempted operation required self healing to be enabled."
	case STATUS_DS_DOMAIN_RENAME_IN_PROGRESS:
		return "The directory service cannot perform the requested operation because a domain rename operation is in progress."
	case STATUS_DISK_QUOTA_EXCEEDED:
		return "An operation failed because the storage quota was exceeded."
	case STATUS_CONTENT_BLOCKED:
		return "An operation failed because the content was blocked."
	case STATUS_BAD_CLUSTERS:
		return "The operation could not be completed due to bad clusters on disk."
	case STATUS_VOLUME_DIRTY:
		return "The operation could not be completed because the volume is dirty. Please run the Chkdsk utility and try again. "
	case STATUS_FILE_CHECKED_OUT:
		return "This file is checked out or locked for editing by another user."
	case STATUS_CHECKOUT_REQUIRED:
		return "The file must be checked out before saving changes."
	case STATUS_BAD_FILE_TYPE:
		return "The file type being saved or retrieved has been blocked."
	case STATUS_FILE_TOO_LARGE:
		return "The file size exceeds the limit allowed and cannot be saved."
	case STATUS_FORMS_AUTH_REQUIRED:
		return "Access Denied. Before opening files in this location, you must first browse to the e.g. site and select the option to log on automatically."
	case STATUS_VIRUS_INFECTED:
		return "The operation did not complete successfully because the file contains a virus."
	case STATUS_VIRUS_DELETED:
		return "This file contains a virus and cannot be opened. Due to the nature of this virus, the file has been removed from this location."
	case STATUS_BAD_MCFG_TABLE:
		return "The resources required for this device conflict with the MCFG table."
	case STATUS_CANNOT_BREAK_OPLOCK:
		return "The operation did not complete successfully because it would cause an oplock to be broken. The caller has requested that existing oplocks not be broken."
	case STATUS_WOW_ASSERTION:
		return "WOW Assertion Error."
	case STATUS_INVALID_SIGNATURE:
		return "The cryptographic signature is invalid."
	case STATUS_HMAC_NOT_SUPPORTED:
		return "The cryptographic provider does not support HMAC."
	case STATUS_IPSEC_QUEUE_OVERFLOW:
		return "The IPsec queue overflowed."
	case STATUS_ND_QUEUE_OVERFLOW:
		return "The neighbor discovery queue overflowed."
	case STATUS_HOPLIMIT_EXCEEDED:
		return "An Internet Control Message Protocol (ICMP) hop limit exceeded error was received."
	case STATUS_PROTOCOL_NOT_SUPPORTED:
		return "The protocol is not installed on the local machine."
	case STATUS_LOST_WRITEBEHIND_DATA_NETWORK_DISCONNECTED:
		return "{Delayed Write Failed} Windows was unable to save all the data for the file %hs; the data has been lost. This error may be caused by network connectivity issues. Try to save this file elsewhere."
	case STATUS_LOST_WRITEBEHIND_DATA_NETWORK_SERVER_ERROR:
		return "{Delayed Write Failed} Windows was unable to save all the data for the file %hs; the data has been lost. This error was returned by the server on which the file exists. Try to save this file elsewhere."
	case STATUS_LOST_WRITEBEHIND_DATA_LOCAL_DISK_ERROR:
		return "{Delayed Write Failed} Windows was unable to save all the data for the file %hs; the data has been lost. This error may be caused if the device has been removed or the media is write-protected."
	case STATUS_XML_PARSE_ERROR:
		return "Windows was unable to parse the requested XML data."
	case STATUS_XMLDSIG_ERROR:
		return "An error was encountered while processing an XML digital signature."
	case STATUS_WRONG_COMPARTMENT:
		return "This indicates that the caller made the connection request in the wrong routing compartment."
	case STATUS_AUTHIP_FAILURE:
		return "This indicates that there was an AuthIP failure when attempting to connect to the remote host."
	case STATUS_DS_OID_MAPPED_GROUP_CANT_HAVE_MEMBERS:
		return "OID mapped groups cannot have members."
	case STATUS_DS_OID_NOT_FOUND:
		return "The specified OID cannot be found."
	case STATUS_HASH_NOT_SUPPORTED:
		return "Hash generation for the specified version and hash type is not enabled on server."
	case STATUS_HASH_NOT_PRESENT:
		return "The hash requests is not present or not up to date with the current file contents."
	case STATUS_OFFLOAD_READ_FLT_NOT_SUPPORTED:
		return "A file system filter on the server has not opted in for Offload Read support."
	case STATUS_OFFLOAD_WRITE_FLT_NOT_SUPPORTED:
		return "A file system filter on the server has not opted in for Offload Write support."
	case STATUS_OFFLOAD_READ_FILE_NOT_SUPPORTED:
		return "Offload read operations cannot be performed on:   Compressed files   Sparse files   Encrypted files   File system metadata files"
	case STATUS_OFFLOAD_WRITE_FILE_NOT_SUPPORTED:
		return "Offload write operations cannot be performed on:   Compressed files   Sparse files   Encrypted files   File system metadata files"
	case DBG_NO_STATE_CHANGE:
		return "The debugger did not perform a state change."
	case DBG_APP_NOT_IDLE:
		return "The debugger found that the application is not idle."
	case RPC_NT_INVALID_STRING_BINDING:
		return "The string binding is invalid."
	case RPC_NT_WRONG_KIND_OF_BINDING:
		return "The binding handle is not the correct type."
	case RPC_NT_INVALID_BINDING:
		return "The binding handle is invalid."
	case RPC_NT_PROTSEQ_NOT_SUPPORTED:
		return "The RPC protocol sequence is not supported."
	case RPC_NT_INVALID_RPC_PROTSEQ:
		return "The RPC protocol sequence is invalid."
	case RPC_NT_INVALID_STRING_UUID:
		return "The string UUID is invalid."
	case RPC_NT_INVALID_ENDPOINT_FORMAT:
		return "The endpoint format is invalid."
	case RPC_NT_INVALID_NET_ADDR:
		return "The network address is invalid."
	case RPC_NT_NO_ENDPOINT_FOUND:
		return "No endpoint was found."
	case RPC_NT_INVALID_TIMEOUT:
		return "The time-out value is invalid."
	case RPC_NT_OBJECT_NOT_FOUND:
		return "The object UUID was not found."
	case RPC_NT_ALREADY_REGISTERED:
		return "The object UUID has already been registered."
	case RPC_NT_TYPE_ALREADY_REGISTERED:
		return "The type UUID has already been registered."
	case RPC_NT_ALREADY_LISTENING:
		return "The RPC server is already listening."
	case RPC_NT_NO_PROTSEQS_REGISTERED:
		return "No protocol sequences have been registered."
	case RPC_NT_NOT_LISTENING:
		return "The RPC server is not listening."
	case RPC_NT_UNKNOWN_MGR_TYPE:
		return "The manager type is unknown."
	case RPC_NT_UNKNOWN_IF:
		return "The interface is unknown."
	case RPC_NT_NO_BINDINGS:
		return "There are no bindings."
	case RPC_NT_NO_PROTSEQS:
		return "There are no protocol sequences."
	case RPC_NT_CANT_CREATE_ENDPOINT:
		return "The endpoint cannot be created."
	case RPC_NT_OUT_OF_RESOURCES:
		return "Insufficient resources are available to complete this operation."
	case RPC_NT_SERVER_UNAVAILABLE:
		return "The RPC server is unavailable."
	case RPC_NT_SERVER_TOO_BUSY:
		return "The RPC server is too busy to complete this operation."
	case RPC_NT_INVALID_NETWORK_OPTIONS:
		return "The network options are invalid."
	case RPC_NT_NO_CALL_ACTIVE:
		return "No RPCs are active on this thread."
	case RPC_NT_CALL_FAILED:
		return "The RPC failed."
	case RPC_NT_CALL_FAILED_DNE:
		return "The RPC failed and did not execute."
	case RPC_NT_PROTOCOL_ERROR:
		return "An RPC protocol error occurred."
	case RPC_NT_UNSUPPORTED_TRANS_SYN:
		return "The RPC server does not support the transfer syntax."
	case RPC_NT_UNSUPPORTED_TYPE:
		return "The type UUID is not supported."
	case RPC_NT_INVALID_TAG:
		return "The tag is invalid."
	case RPC_NT_INVALID_BOUND:
		return "The array bounds are invalid."
	case RPC_NT_NO_ENTRY_NAME:
		return "The binding does not contain an entry name."
	case RPC_NT_INVALID_NAME_SYNTAX:
		return "The name syntax is invalid."
	case RPC_NT_UNSUPPORTED_NAME_SYNTAX:
		return "The name syntax is not supported."
	case RPC_NT_UUID_NO_ADDRESS:
		return "No network address is available to construct a UUID."
	case RPC_NT_DUPLICATE_ENDPOINT:
		return "The endpoint is a duplicate."
	case RPC_NT_UNKNOWN_AUTHN_TYPE:
		return "The authentication type is unknown."
	case RPC_NT_MAX_CALLS_TOO_SMALL:
		return "The maximum number of calls is too small."
	case RPC_NT_STRING_TOO_LONG:
		return "The string is too long."
	case RPC_NT_PROTSEQ_NOT_FOUND:
		return "The RPC protocol sequence was not found."
	case RPC_NT_PROCNUM_OUT_OF_RANGE:
		return "The procedure number is out of range."
	case RPC_NT_BINDING_HAS_NO_AUTH:
		return "The binding does not contain any authentication information."
	case RPC_NT_UNKNOWN_AUTHN_SERVICE:
		return "The authentication service is unknown."
	case RPC_NT_UNKNOWN_AUTHN_LEVEL:
		return "The authentication level is unknown."
	case RPC_NT_INVALID_AUTH_IDENTITY:
		return "The security context is invalid."
	case RPC_NT_UNKNOWN_AUTHZ_SERVICE:
		return "The authorization service is unknown."
	case EPT_NT_INVALID_ENTRY:
		return "The entry is invalid."
	case EPT_NT_CANT_PERFORM_OP:
		return "The operation cannot be performed."
	case EPT_NT_NOT_REGISTERED:
		return "No more endpoints are available from the endpoint mapper."
	case RPC_NT_NOTHING_TO_EXPORT:
		return "No interfaces have been exported."
	case RPC_NT_INCOMPLETE_NAME:
		return "The entry name is incomplete."
	case RPC_NT_INVALID_VERS_OPTION:
		return "The version option is invalid."
	case RPC_NT_NO_MORE_MEMBERS:
		return "There are no more members."
	case RPC_NT_NOT_ALL_OBJS_UNEXPORTED:
		return "There is nothing to unexport."
	case RPC_NT_INTERFACE_NOT_FOUND:
		return "The interface was not found."
	case RPC_NT_ENTRY_ALREADY_EXISTS:
		return "The entry already exists."
	case RPC_NT_ENTRY_NOT_FOUND:
		return "The entry was not found."
	case RPC_NT_NAME_SERVICE_UNAVAILABLE:
		return "The name service is unavailable."
	case RPC_NT_INVALID_NAF_ID:
		return "The network address family is invalid."
	case RPC_NT_CANNOT_SUPPORT:
		return "The requested operation is not supported."
	case RPC_NT_NO_CONTEXT_AVAILABLE:
		return "No security context is available to allow impersonation."
	case RPC_NT_INTERNAL_ERROR:
		return "An internal error occurred in the RPC."
	case RPC_NT_ZERO_DIVIDE:
		return "The RPC server attempted to divide an integer by zero."
	case RPC_NT_ADDRESS_ERROR:
		return "An addressing error occurred in the RPC server."
	case RPC_NT_FP_DIV_ZERO:
		return "A floating point operation at the RPC server caused a divide by zero."
	case RPC_NT_FP_UNDERFLOW:
		return "A floating point underflow occurred at the RPC server."
	case RPC_NT_FP_OVERFLOW:
		return "A floating point overflow occurred at the RPC server."
	case RPC_NT_CALL_IN_PROGRESS:
		return "An RPC is already in progress for this thread."
	case RPC_NT_NO_MORE_BINDINGS:
		return "There are no more bindings."
	case RPC_NT_GROUP_MEMBER_NOT_FOUND:
		return "The group member was not found."
	case EPT_NT_CANT_CREATE:
		return "The endpoint mapper database entry could not be created."
	case RPC_NT_INVALID_OBJECT:
		return "The object UUID is the nil UUID."
	case RPC_NT_NO_INTERFACES:
		return "No interfaces have been registered."
	case RPC_NT_CALL_CANCELLED:
		return "The RPC was canceled."
	case RPC_NT_BINDING_INCOMPLETE:
		return "The binding handle does not contain all the required information."
	case RPC_NT_COMM_FAILURE:
		return "A communications failure occurred during an RPC."
	case RPC_NT_UNSUPPORTED_AUTHN_LEVEL:
		return "The requested authentication level is not supported."
	case RPC_NT_NO_PRINC_NAME:
		return "No principal name was registered."
	case RPC_NT_NOT_RPC_ERROR:
		return "The error specified is not a valid Windows RPC error code."
	case RPC_NT_SEC_PKG_ERROR:
		return "A security package-specific error occurred."
	case RPC_NT_NOT_CANCELLED:
		return "The thread was not canceled."
	case RPC_NT_INVALID_ASYNC_HANDLE:
		return "Invalid asynchronous RPC handle."
	case RPC_NT_INVALID_ASYNC_CALL:
		return "Invalid asynchronous RPC call handle for this operation."
	case RPC_NT_PROXY_ACCESS_DENIED:
		return "Access to the HTTP proxy is denied."
	case RPC_NT_NO_MORE_ENTRIES:
		return "The list of RPC servers available for auto-handle binding has been exhausted."
	case RPC_NT_SS_CHAR_TRANS_OPEN_FAIL:
		return "The file designated by DCERPCCHARTRANS cannot be opened."
	case RPC_NT_SS_CHAR_TRANS_SHORT_FILE:
		return "The file containing the character translation table has fewer than 512 bytes."
	case RPC_NT_SS_IN_NULL_CONTEXT:
		return "A null context handle is passed as an [in] parameter."
	case RPC_NT_SS_CONTEXT_MISMATCH:
		return "The context handle does not match any known context handles."
	case RPC_NT_SS_CONTEXT_DAMAGED:
		return "The context handle changed during a call."
	case RPC_NT_SS_HANDLES_MISMATCH:
		return "The binding handles passed to an RPC do not match."
	case RPC_NT_SS_CANNOT_GET_CALL_HANDLE:
		return "The stub is unable to get the call handle."
	case RPC_NT_NULL_REF_POINTER:
		return "A null reference pointer was passed to the stub."
	case RPC_NT_ENUM_VALUE_OUT_OF_RANGE:
		return "The enumeration value is out of range."
	case RPC_NT_BYTE_COUNT_TOO_SMALL:
		return "The byte count is too small."
	case RPC_NT_BAD_STUB_DATA:
		return "The stub received bad data."
	case RPC_NT_INVALID_ES_ACTION:
		return "Invalid operation on the encoding/decoding handle."
	case RPC_NT_WRONG_ES_VERSION:
		return "Incompatible version of the serializing package."
	case RPC_NT_WRONG_STUB_VERSION:
		return "Incompatible version of the RPC stub."
	case RPC_NT_INVALID_PIPE_OBJECT:
		return "The RPC pipe object is invalid or corrupt."
	case RPC_NT_INVALID_PIPE_OPERATION:
		return "An invalid operation was attempted on an RPC pipe object."
	case RPC_NT_WRONG_PIPE_VERSION:
		return "Unsupported RPC pipe version."
	case RPC_NT_PIPE_CLOSED:
		return "The RPC pipe object has already been closed."
	case RPC_NT_PIPE_DISCIPLINE_ERROR:
		return "The RPC call completed before all pipes were processed."
	case RPC_NT_PIPE_EMPTY:
		return "No more data is available from the RPC pipe."
	case STATUS_PNP_BAD_MPS_TABLE:
		return "A device is missing in the system BIOS MPS table. This device will not be used. Contact your system vendor for a system BIOS update."
	case STATUS_PNP_TRANSLATION_FAILED:
		return "A translator failed to translate resources."
	case STATUS_PNP_IRQ_TRANSLATION_FAILED:
		return "An IRQ translator failed to translate resources."
	case STATUS_PNP_INVALID_ID:
		return "Driver %2 returned an invalid ID for a child device (%3)."
	case STATUS_IO_REISSUE_AS_CACHED:
		return "Reissue the given operation as a cached I/O operation"
	case STATUS_CTX_WINSTATION_NAME_INVALID:
		return "Session name %1 is invalid."
	case STATUS_CTX_INVALID_PD:
		return "The protocol driver %1 is invalid."
	case STATUS_CTX_PD_NOT_FOUND:
		return "The protocol driver %1 was not found in the system path."
	case STATUS_CTX_CLOSE_PENDING:
		return "A close operation is pending on the terminal connection."
	case STATUS_CTX_NO_OUTBUF:
		return "No free output buffers are available."
	case STATUS_CTX_MODEM_INF_NOT_FOUND:
		return "The MODEM.INF file was not found."
	case STATUS_CTX_INVALID_MODEMNAME:
		return "The modem (%1) was not found in the MODEM.INF file."
	case STATUS_CTX_RESPONSE_ERROR:
		return "The modem did not accept the command sent to it. Verify that the configured modem name matches the attached modem."
	case STATUS_CTX_MODEM_RESPONSE_TIMEOUT:
		return "The modem did not respond to the command sent to it. Verify that the modem cable is properly attached and the modem is turned on."
	case STATUS_CTX_MODEM_RESPONSE_NO_CARRIER:
		return "Carrier detection has failed or the carrier has been dropped due to disconnection."
	case STATUS_CTX_MODEM_RESPONSE_NO_DIALTONE:
		return "A dial tone was not detected within the required time. Verify that the phone cable is properly attached and functional."
	case STATUS_CTX_MODEM_RESPONSE_BUSY:
		return "A busy signal was detected at a remote site on callback."
	case STATUS_CTX_MODEM_RESPONSE_VOICE:
		return "A voice was detected at a remote site on callback."
	case STATUS_CTX_TD_ERROR:
		return "Transport driver error."
	case STATUS_CTX_LICENSE_CLIENT_INVALID:
		return "The client you are using is not licensed to use this system. Your logon request is denied."
	case STATUS_CTX_LICENSE_NOT_AVAILABLE:
		return "The system has reached its licensed logon limit. Try again later."
	case STATUS_CTX_LICENSE_EXPIRED:
		return "The system license has expired. Your logon request is denied."
	case STATUS_CTX_WINSTATION_NOT_FOUND:
		return "The specified session cannot be found."
	case STATUS_CTX_WINSTATION_NAME_COLLISION:
		return "The specified session name is already in use."
	case STATUS_CTX_WINSTATION_BUSY:
		return "The requested operation cannot be completed because the terminal connection is currently processing a connect, disconnect, reset, or delete operation."
	case STATUS_CTX_BAD_VIDEO_MODE:
		return "An attempt has been made to connect to a session whose video mode is not supported by the current client."
	case STATUS_CTX_GRAPHICS_INVALID:
		return "The application attempted to enable DOS graphics mode. DOS graphics mode is not supported."
	case STATUS_CTX_NOT_CONSOLE:
		return "The requested operation can be performed only on the system console. This is most often the result of a driver or system DLL requiring direct console access."
	case STATUS_CTX_CLIENT_QUERY_TIMEOUT:
		return "The client failed to respond to the server connect message."
	case STATUS_CTX_CONSOLE_DISCONNECT:
		return "Disconnecting the console session is not supported."
	case STATUS_CTX_CONSOLE_CONNECT:
		return "Reconnecting a disconnected session to the console is not supported."
	case STATUS_CTX_SHADOW_DENIED:
		return "The request to control another session remotely was denied."
	case STATUS_CTX_WINSTATION_ACCESS_DENIED:
		return "A process has requested access to a session, but has not been granted those access rights."
	case STATUS_CTX_INVALID_WD:
		return "The terminal connection driver %1 is invalid."
	case STATUS_CTX_WD_NOT_FOUND:
		return "The terminal connection driver %1 was not found in the system path."
	case STATUS_CTX_SHADOW_INVALID:
		return "The requested session cannot be controlled remotely. You cannot control your own session, a session that is trying to control your session, a session that has no user logged on, or other sessions from the console."
	case STATUS_CTX_SHADOW_DISABLED:
		return "The requested session is not configured to allow remote control."
	case STATUS_RDP_PROTOCOL_ERROR:
		return "The RDP protocol component %2 detected an error in the protocol stream and has disconnected the client."
	case STATUS_CTX_CLIENT_LICENSE_NOT_SET:
		return "Your request to connect to this terminal server has been rejected. Your terminal server client license number has not been entered for this copy of the terminal client. Contact your system administrator for help in entering a valid, unique license number for this terminal server client. Click OK to continue."
	case STATUS_CTX_CLIENT_LICENSE_IN_USE:
		return "Your request to connect to this terminal server has been rejected. Your terminal server client license number is currently being used by another user. Contact your system administrator to obtain a new copy of the terminal server client with a valid, unique license number. Click OK to continue."
	case STATUS_CTX_SHADOW_ENDED_BY_MODE_CHANGE:
		return "The remote control of the console was terminated because the display mode was changed. Changing the display mode in a remote control session is not supported."
	case STATUS_CTX_SHADOW_NOT_RUNNING:
		return "Remote control could not be terminated because the specified session is not currently being remotely controlled."
	case STATUS_CTX_LOGON_DISABLED:
		return "Your interactive logon privilege has been disabled. Contact your system administrator."
	case STATUS_CTX_SECURITY_LAYER_ERROR:
		return "The terminal server security layer detected an error in the protocol stream and has disconnected the client."
	case STATUS_TS_INCOMPATIBLE_SESSIONS:
		return "The target session is incompatible with the current session."
	case STATUS_MUI_FILE_NOT_FOUND:
		return "The resource loader failed to find an MUI file."
	case STATUS_MUI_INVALID_FILE:
		return "The resource loader failed to load an MUI file because the file failed to pass validation."
	case STATUS_MUI_INVALID_RC_CONFIG:
		return "The RC manifest is corrupted with garbage data, is an unsupported version, or is missing a required item."
	case STATUS_MUI_INVALID_LOCALE_NAME:
		return "The RC manifest has an invalid culture name."
	case STATUS_MUI_INVALID_ULTIMATEFALLBACK_NAME:
		return "The RC manifest has and invalid ultimate fallback name."
	case STATUS_MUI_FILE_NOT_LOADED:
		return "The resource loader cache does not have a loaded MUI entry."
	case STATUS_RESOURCE_ENUM_USER_STOP:
		return "The user stopped resource enumeration."
	case STATUS_CLUSTER_INVALID_NODE:
		return "The cluster node is not valid."
	case STATUS_CLUSTER_NODE_EXISTS:
		return "The cluster node already exists."
	case STATUS_CLUSTER_JOIN_IN_PROGRESS:
		return "A node is in the process of joining the cluster."
	case STATUS_CLUSTER_NODE_NOT_FOUND:
		return "The cluster node was not found."
	case STATUS_CLUSTER_LOCAL_NODE_NOT_FOUND:
		return "The cluster local node information was not found."
	case STATUS_CLUSTER_NETWORK_EXISTS:
		return "The cluster network already exists."
	case STATUS_CLUSTER_NETWORK_NOT_FOUND:
		return "The cluster network was not found."
	case STATUS_CLUSTER_NETINTERFACE_EXISTS:
		return "The cluster network interface already exists."
	case STATUS_CLUSTER_NETINTERFACE_NOT_FOUND:
		return "The cluster network interface was not found."
	case STATUS_CLUSTER_INVALID_REQUEST:
		return "The cluster request is not valid for this object."
	case STATUS_CLUSTER_INVALID_NETWORK_PROVIDER:
		return "The cluster network provider is not valid."
	case STATUS_CLUSTER_NODE_DOWN:
		return "The cluster node is down."
	case STATUS_CLUSTER_NODE_UNREACHABLE:
		return "The cluster node is not reachable."
	case STATUS_CLUSTER_NODE_NOT_MEMBER:
		return "The cluster node is not a member of the cluster."
	case STATUS_CLUSTER_JOIN_NOT_IN_PROGRESS:
		return "A cluster join operation is not in progress."
	case STATUS_CLUSTER_INVALID_NETWORK:
		return "The cluster network is not valid."
	case STATUS_CLUSTER_NO_NET_ADAPTERS:
		return "No network adapters are available."
	case STATUS_CLUSTER_NODE_UP:
		return "The cluster node is up."
	case STATUS_CLUSTER_NODE_PAUSED:
		return "The cluster node is paused."
	case STATUS_CLUSTER_NODE_NOT_PAUSED:
		return "The cluster node is not paused."
	case STATUS_CLUSTER_NO_SECURITY_CONTEXT:
		return "No cluster security context is available."
	case STATUS_CLUSTER_NETWORK_NOT_INTERNAL:
		return "The cluster network is not configured for internal cluster communication."
	case STATUS_CLUSTER_POISONED:
		return "The cluster node has been poisoned."
	case STATUS_ACPI_INVALID_OPCODE:
		return "An attempt was made to run an invalid AML opcode."
	case STATUS_ACPI_STACK_OVERFLOW:
		return "The AML interpreter stack has overflowed."
	case STATUS_ACPI_ASSERT_FAILED:
		return "An inconsistent state has occurred."
	case STATUS_ACPI_INVALID_INDEX:
		return "An attempt was made to access an array outside its bounds."
	case STATUS_ACPI_INVALID_ARGUMENT:
		return "A required argument was not specified."
	case STATUS_ACPI_FATAL:
		return "A fatal error has occurred."
	case STATUS_ACPI_INVALID_SUPERNAME:
		return "An invalid SuperName was specified."
	case STATUS_ACPI_INVALID_ARGTYPE:
		return "An argument with an incorrect type was specified."
	case STATUS_ACPI_INVALID_OBJTYPE:
		return "An object with an incorrect type was specified."
	case STATUS_ACPI_INVALID_TARGETTYPE:
		return "A target with an incorrect type was specified."
	case STATUS_ACPI_INCORRECT_ARGUMENT_COUNT:
		return "An incorrect number of arguments was specified."
	case STATUS_ACPI_ADDRESS_NOT_MAPPED:
		return "An address failed to translate."
	case STATUS_ACPI_INVALID_EVENTTYPE:
		return "An incorrect event type was specified."
	case STATUS_ACPI_HANDLER_COLLISION:
		return "A handler for the target already exists."
	case STATUS_ACPI_INVALID_DATA:
		return "Invalid data for the target was specified."
	case STATUS_ACPI_INVALID_REGION:
		return "An invalid region for the target was specified."
	case STATUS_ACPI_INVALID_ACCESS_SIZE:
		return "An attempt was made to access a field outside the defined range."
	case STATUS_ACPI_ACQUIRE_GLOBAL_LOCK:
		return "The global system lock could not be acquired."
	case STATUS_ACPI_ALREADY_INITIALIZED:
		return "An attempt was made to reinitialize the ACPI subsystem."
	case STATUS_ACPI_NOT_INITIALIZED:
		return "The ACPI subsystem has not been initialized."
	case STATUS_ACPI_INVALID_MUTEX_LEVEL:
		return "An incorrect mutex was specified."
	case STATUS_ACPI_MUTEX_NOT_OWNED:
		return "The mutex is not currently owned."
	case STATUS_ACPI_MUTEX_NOT_OWNER:
		return "An attempt was made to access the mutex by a process that was not the owner."
	case STATUS_ACPI_RS_ACCESS:
		return "An error occurred during an access to region space."
	case STATUS_ACPI_INVALID_TABLE:
		return "An attempt was made to use an incorrect table."
	case STATUS_ACPI_REG_HANDLER_FAILED:
		return "The registration of an ACPI event failed."
	case STATUS_ACPI_POWER_REQUEST_FAILED:
		return "An ACPI power object failed to transition state."
	case STATUS_SXS_SECTION_NOT_FOUND:
		return "The requested section is not present in the activation context."
	case STATUS_SXS_CANT_GEN_ACTCTX:
		return "Windows was unble to process the application binding information. Refer to the system event log for further information."
	case STATUS_SXS_INVALID_ACTCTXDATA_FORMAT:
		return "The application binding data format is invalid."
	case STATUS_SXS_ASSEMBLY_NOT_FOUND:
		return "The referenced assembly is not installed on the system."
	case STATUS_SXS_MANIFEST_FORMAT_ERROR:
		return "The manifest file does not begin with the required tag and format information."
	case STATUS_SXS_MANIFEST_PARSE_ERROR:
		return "The manifest file contains one or more syntax errors."
	case STATUS_SXS_ACTIVATION_CONTEXT_DISABLED:
		return "The application attempted to activate a disabled activation context."
	case STATUS_SXS_KEY_NOT_FOUND:
		return "The requested lookup key was not found in any active activation context."
	case STATUS_SXS_VERSION_CONFLICT:
		return "A component version required by the application conflicts with another component version that is already active."
	case STATUS_SXS_WRONG_SECTION_TYPE:
		return "The type requested activation context section does not match the query API used."
	case STATUS_SXS_THREAD_QUERIES_DISABLED:
		return "Lack of system resources has required isolated activation to be disabled for the current thread of execution."
	case STATUS_SXS_ASSEMBLY_MISSING:
		return "The referenced assembly could not be found."
	case STATUS_SXS_PROCESS_DEFAULT_ALREADY_SET:
		return "An attempt to set the process default activation context failed because the process default activation context was already set."
	case STATUS_SXS_EARLY_DEACTIVATION:
		return "The activation context being deactivated is not the most recently activated one."
	case STATUS_SXS_INVALID_DEACTIVATION:
		return "The activation context being deactivated is not active for the current thread of execution."
	case STATUS_SXS_MULTIPLE_DEACTIVATION:
		return "The activation context being deactivated has already been deactivated."
	case STATUS_SXS_SYSTEM_DEFAULT_ACTIVATION_CONTEXT_EMPTY:
		return "The activation context of the system default assembly could not be generated."
	case STATUS_SXS_PROCESS_TERMINATION_REQUESTED:
		return "A component used by the isolation facility has requested that the process be terminated."
	case STATUS_SXS_CORRUPT_ACTIVATION_STACK:
		return "The activation context activation stack for the running thread of execution is corrupt."
	case STATUS_SXS_CORRUPTION:
		return "The application isolation metadata for this process or thread has become corrupt."
	case STATUS_SXS_INVALID_IDENTITY_ATTRIBUTE_VALUE:
		return "The value of an attribute in an identity is not within the legal range."
	case STATUS_SXS_INVALID_IDENTITY_ATTRIBUTE_NAME:
		return "The name of an attribute in an identity is not within the legal range."
	case STATUS_SXS_IDENTITY_DUPLICATE_ATTRIBUTE:
		return "An identity contains two definitions for the same attribute."
	case STATUS_SXS_IDENTITY_PARSE_ERROR:
		return "The identity string is malformed. This may be due to a trailing comma, more than two unnamed attributes, a missing attribute name, or a missing attribute value."
	case STATUS_SXS_COMPONENT_STORE_CORRUPT:
		return "The component store has become corrupted."
	case STATUS_SXS_FILE_HASH_MISMATCH:
		return "A component's file does not match the verification information present in the component manifest."
	case STATUS_SXS_MANIFEST_IDENTITY_SAME_BUT_CONTENTS_DIFFERENT:
		return "The identities of the manifests are identical, but their contents are different."
	case STATUS_SXS_IDENTITIES_DIFFERENT:
		return "The component identities are different."
	case STATUS_SXS_ASSEMBLY_IS_NOT_A_DEPLOYMENT:
		return "The assembly is not a deployment."
	case STATUS_SXS_FILE_NOT_PART_OF_ASSEMBLY:
		return "The file is not a part of the assembly."
	case STATUS_ADVANCED_INSTALLER_FAILED:
		return "An advanced installer failed during setup or servicing."
	case STATUS_XML_ENCODING_MISMATCH:
		return "The character encoding in the XML declaration did not match the encoding used in the document."
	case STATUS_SXS_MANIFEST_TOO_BIG:
		return "The size of the manifest exceeds the maximum allowed."
	case STATUS_SXS_SETTING_NOT_REGISTERED:
		return "The setting is not registered."
	case STATUS_SXS_TRANSACTION_CLOSURE_INCOMPLETE:
		return "One or more required transaction members are not present."
	case STATUS_SMI_PRIMITIVE_INSTALLER_FAILED:
		return "The SMI primitive installer failed during setup or servicing."
	case STATUS_GENERIC_COMMAND_FAILED:
		return "A generic command executable returned a result that indicates failure."
	case STATUS_SXS_FILE_HASH_MISSING:
		return "A component is missing file verification information in its manifest."
	case STATUS_TRANSACTIONAL_CONFLICT:
		return "The function attempted to use a name that is reserved for use by another transaction."
	case STATUS_INVALID_TRANSACTION:
		return "The transaction handle associated with this operation is invalid."
	case STATUS_TRANSACTION_NOT_ACTIVE:
		return "The requested operation was made in the context of a transaction that is no longer active."
	case STATUS_TM_INITIALIZATION_FAILED:
		return "The transaction manager was unable to be successfully initialized. Transacted operations are not supported."
	case STATUS_RM_NOT_ACTIVE:
		return "Transaction support within the specified file system resource manager was not started or was shut down due to an error."
	case STATUS_RM_METADATA_CORRUPT:
		return "The metadata of the resource manager has been corrupted. The resource manager will not function."
	case STATUS_TRANSACTION_NOT_JOINED:
		return "The resource manager attempted to prepare a transaction that it has not successfully joined."
	case STATUS_DIRECTORY_NOT_RM:
		return "The specified directory does not contain a file system resource manager."
	case STATUS_TRANSACTIONS_UNSUPPORTED_REMOTE:
		return "The remote server or share does not support transacted file operations."
	case STATUS_LOG_RESIZE_INVALID_SIZE:
		return "The requested log size for the file system resource manager is invalid."
	case STATUS_REMOTE_FILE_VERSION_MISMATCH:
		return "The remote server sent mismatching version number or Fid for a file opened with transactions."
	case STATUS_CRM_PROTOCOL_ALREADY_EXISTS:
		return "The resource manager tried to register a protocol that already exists."
	case STATUS_TRANSACTION_PROPAGATION_FAILED:
		return "The attempt to propagate the transaction failed."
	case STATUS_CRM_PROTOCOL_NOT_FOUND:
		return "The requested propagation protocol was not registered as a CRM."
	case STATUS_TRANSACTION_SUPERIOR_EXISTS:
		return "The transaction object already has a superior enlistment, and the caller attempted an operation that would have created a new superior. Only a single superior enlistment is allowed."
	case STATUS_TRANSACTION_REQUEST_NOT_VALID:
		return "The requested operation is not valid on the transaction object in its current state."
	case STATUS_TRANSACTION_NOT_REQUESTED:
		return "The caller has called a response API, but the response is not expected because the transaction manager did not issue the corresponding request to the caller."
	case STATUS_TRANSACTION_ALREADY_ABORTED:
		return "It is too late to perform the requested operation, because the transaction has already been aborted."
	case STATUS_TRANSACTION_ALREADY_COMMITTED:
		return "It is too late to perform the requested operation, because the transaction has already been committed."
	case STATUS_TRANSACTION_INVALID_MARSHALL_BUFFER:
		return "The buffer passed in to NtPushTransaction or NtPullTransaction is not in a valid format."
	case STATUS_CURRENT_TRANSACTION_NOT_VALID:
		return "The current transaction context associated with the thread is not a valid handle to a transaction object."
	case STATUS_LOG_GROWTH_FAILED:
		return "An attempt to create space in the transactional resource manager's log failed. The failure status has been recorded in the event log."
	case STATUS_OBJECT_NO_LONGER_EXISTS:
		return "The object (file, stream, or link) that corresponds to the handle has been deleted by a transaction savepoint rollback."
	case STATUS_STREAM_MINIVERSION_NOT_FOUND:
		return "The specified file miniversion was not found for this transacted file open."
	case STATUS_STREAM_MINIVERSION_NOT_VALID:
		return "The specified file miniversion was found but has been invalidated. The most likely cause is a transaction savepoint rollback."
	case STATUS_MINIVERSION_INACCESSIBLE_FROM_SPECIFIED_TRANSACTION:
		return "A miniversion may be opened only in the context of the transaction that created it."
	case STATUS_CANT_OPEN_MINIVERSION_WITH_MODIFY_INTENT:
		return "It is not possible to open a miniversion with modify access."
	case STATUS_CANT_CREATE_MORE_STREAM_MINIVERSIONS:
		return "It is not possible to create any more miniversions for this stream."
	case STATUS_HANDLE_NO_LONGER_VALID:
		return "The handle has been invalidated by a transaction. The most likely cause is the presence of memory mapping on a file or an open handle when the transaction ended or rolled back to savepoint."
	case STATUS_LOG_CORRUPTION_DETECTED:
		return "The log data is corrupt."
	case STATUS_RM_DISCONNECTED:
		return "The transaction outcome is unavailable because the resource manager responsible for it is disconnected."
	case STATUS_ENLISTMENT_NOT_SUPERIOR:
		return "The request was rejected because the enlistment in question is not a superior enlistment."
	case STATUS_FILE_IDENTITY_NOT_PERSISTENT:
		return "The file cannot be opened in a transaction because its identity depends on the outcome of an unresolved transaction."
	case STATUS_CANT_BREAK_TRANSACTIONAL_DEPENDENCY:
		return "The operation cannot be performed because another transaction is depending on this property not changing."
	case STATUS_CANT_CROSS_RM_BOUNDARY:
		return "The operation would involve a single file with two transactional resource managers and is, therefore, not allowed."
	case STATUS_TXF_DIR_NOT_EMPTY:
		return "The $Txf directory must be empty for this operation to succeed."
	case STATUS_INDOUBT_TRANSACTIONS_EXIST:
		return "The operation would leave a transactional resource manager in an inconsistent state and is therefore not allowed."
	case STATUS_TM_VOLATILE:
		return "The operation could not be completed because the transaction manager does not have a log."
	case STATUS_ROLLBACK_TIMER_EXPIRED:
		return "A rollback could not be scheduled because a previously scheduled rollback has already executed or been queued for execution."
	case STATUS_TXF_ATTRIBUTE_CORRUPT:
		return "The transactional metadata attribute on the file or directory %hs is corrupt and unreadable."
	case STATUS_EFS_NOT_ALLOWED_IN_TRANSACTION:
		return "The encryption operation could not be completed because a transaction is active."
	case STATUS_TRANSACTIONAL_OPEN_NOT_ALLOWED:
		return "This object is not allowed to be opened in a transaction."
	case STATUS_TRANSACTED_MAPPING_UNSUPPORTED_REMOTE:
		return "Memory mapping (creating a mapped section) a remote file under a transaction is not supported."
	case STATUS_TRANSACTION_REQUIRED_PROMOTION:
		return "Promotion was required to allow the resource manager to enlist, but the transaction was set to disallow it."
	case STATUS_CANNOT_EXECUTE_FILE_IN_TRANSACTION:
		return "This file is open for modification in an unresolved transaction and may be opened for execute only by a transacted reader."
	case STATUS_TRANSACTIONS_NOT_FROZEN:
		return "The request to thaw frozen transactions was ignored because transactions were not previously frozen."
	case STATUS_TRANSACTION_FREEZE_IN_PROGRESS:
		return "Transactions cannot be frozen because a freeze is already in progress."
	case STATUS_NOT_SNAPSHOT_VOLUME:
		return "The target volume is not a snapshot volume. This operation is valid only on a volume mounted as a snapshot."
	case STATUS_NO_SAVEPOINT_WITH_OPEN_FILES:
		return "The savepoint operation failed because files are open on the transaction, which is not permitted."
	case STATUS_SPARSE_NOT_ALLOWED_IN_TRANSACTION:
		return "The sparse operation could not be completed because a transaction is active on the file."
	case STATUS_TM_IDENTITY_MISMATCH:
		return "The call to create a transaction manager object failed because the Tm Identity that is stored in the log file does not match the Tm Identity that was passed in as an argument."
	case STATUS_FLOATED_SECTION:
		return "I/O was attempted on a section object that has been floated as a result of a transaction ending. There is no valid data."
	case STATUS_CANNOT_ACCEPT_TRANSACTED_WORK:
		return "The transactional resource manager cannot currently accept transacted work due to a transient condition, such as low resources."
	case STATUS_CANNOT_ABORT_TRANSACTIONS:
		return "The transactional resource manager had too many transactions outstanding that could not be aborted. The transactional resource manager has been shut down."
	case STATUS_TRANSACTION_NOT_FOUND:
		return "The specified transaction was unable to be opened because it was not found."
	case STATUS_RESOURCEMANAGER_NOT_FOUND:
		return "The specified resource manager was unable to be opened because it was not found."
	case STATUS_ENLISTMENT_NOT_FOUND:
		return "The specified enlistment was unable to be opened because it was not found."
	case STATUS_TRANSACTIONMANAGER_NOT_FOUND:
		return "The specified transaction manager was unable to be opened because it was not found."
	case STATUS_TRANSACTIONMANAGER_NOT_ONLINE:
		return "The specified resource manager was unable to create an enlistment because its associated transaction manager is not online."
	case STATUS_TRANSACTIONMANAGER_RECOVERY_NAME_COLLISION:
		return "The specified transaction manager was unable to create the objects contained in its log file in the Ob namespace. Therefore, the transaction manager was unable to recover."
	case STATUS_TRANSACTION_NOT_ROOT:
		return "The call to create a superior enlistment on this transaction object could not be completed because the transaction object specified for the enlistment is a subordinate branch of the transaction. Only the root of the transaction can be enlisted as a superior."
	case STATUS_TRANSACTION_OBJECT_EXPIRED:
		return "Because the associated transaction manager or resource manager has been closed, the handle is no longer valid."
	case STATUS_COMPRESSION_NOT_ALLOWED_IN_TRANSACTION:
		return "The compression operation could not be completed because a transaction is active on the file."
	case STATUS_TRANSACTION_RESPONSE_NOT_ENLISTED:
		return "The specified operation could not be performed on this superior enlistment because the enlistment was not created with the corresponding completion response in the NotificationMask."
	case STATUS_TRANSACTION_RECORD_TOO_LONG:
		return "The specified operation could not be performed because the record to be logged was too long. This can occur because either there are too many enlistments on this transaction or the combined RecoveryInformation being logged on behalf of those enlistments is too long."
	case STATUS_NO_LINK_TRACKING_IN_TRANSACTION:
		return "The link-tracking operation could not be completed because a transaction is active."
	case STATUS_OPERATION_NOT_SUPPORTED_IN_TRANSACTION:
		return "This operation cannot be performed in a transaction."
	case STATUS_TRANSACTION_INTEGRITY_VIOLATED:
		return "The kernel transaction manager had to abort or forget the transaction because it blocked forward progress."
	case STATUS_EXPIRED_HANDLE:
		return "The handle is no longer properly associated with its transaction.\u00a0 It may have been opened in a transactional resource manager that was subsequently forced to restart.\u00a0 Please close the handle and open a new one."
	case STATUS_TRANSACTION_NOT_ENLISTED:
		return "The specified operation could not be performed because the resource manager is not enlisted in the transaction."
	case STATUS_LOG_SECTOR_INVALID:
		return "The log service found an invalid log sector."
	case STATUS_LOG_SECTOR_PARITY_INVALID:
		return "The log service encountered a log sector with invalid block parity."
	case STATUS_LOG_SECTOR_REMAPPED:
		return "The log service encountered a remapped log sector."
	case STATUS_LOG_BLOCK_INCOMPLETE:
		return "The log service encountered a partial or incomplete log block."
	case STATUS_LOG_INVALID_RANGE:
		return "The log service encountered an attempt to access data outside the active log range."
	case STATUS_LOG_BLOCKS_EXHAUSTED:
		return "The log service user-log marshaling buffers are exhausted."
	case STATUS_LOG_READ_CONTEXT_INVALID:
		return "The log service encountered an attempt to read from a marshaling area with an invalid read context."
	case STATUS_LOG_RESTART_INVALID:
		return "The log service encountered an invalid log restart area."
	case STATUS_LOG_BLOCK_VERSION:
		return "The log service encountered an invalid log block version."
	case STATUS_LOG_BLOCK_INVALID:
		return "The log service encountered an invalid log block."
	case STATUS_LOG_READ_MODE_INVALID:
		return "The log service encountered an attempt to read the log with an invalid read mode."
	case STATUS_LOG_METADATA_CORRUPT:
		return "The log service encountered a corrupted metadata file."
	case STATUS_LOG_METADATA_INVALID:
		return "The log service encountered a metadata file that could not be created by the log file system."
	case STATUS_LOG_METADATA_INCONSISTENT:
		return "The log service encountered a metadata file with inconsistent data."
	case STATUS_LOG_RESERVATION_INVALID:
		return "The log service encountered an attempt to erroneously allocate or dispose reservation space."
	case STATUS_LOG_CANT_DELETE:
		return "The log service cannot delete the log file or the file system container."
	case STATUS_LOG_CONTAINER_LIMIT_EXCEEDED:
		return "The log service has reached the maximum allowable containers allocated to a log file."
	case STATUS_LOG_START_OF_LOG:
		return "The log service has attempted to read or write backward past the start of the log."
	case STATUS_LOG_POLICY_ALREADY_INSTALLED:
		return "The log policy could not be installed because a policy of the same type is already present."
	case STATUS_LOG_POLICY_NOT_INSTALLED:
		return "The log policy in question was not installed at the time of the request."
	case STATUS_LOG_POLICY_INVALID:
		return "The installed set of policies on the log is invalid."
	case STATUS_LOG_POLICY_CONFLICT:
		return "A policy on the log in question prevented the operation from completing."
	case STATUS_LOG_PINNED_ARCHIVE_TAIL:
		return "The log space cannot be reclaimed because the log is pinned by the archive tail."
	case STATUS_LOG_RECORD_NONEXISTENT:
		return "The log record is not a record in the log file."
	case STATUS_LOG_RECORDS_RESERVED_INVALID:
		return "The number of reserved log records or the adjustment of the number of reserved log records is invalid."
	case STATUS_LOG_SPACE_RESERVED_INVALID:
		return "The reserved log space or the adjustment of the log space is invalid."
	case STATUS_LOG_TAIL_INVALID:
		return "A new or existing archive tail or the base of the active log is invalid."
	case STATUS_LOG_FULL:
		return "The log space is exhausted."
	case STATUS_LOG_MULTIPLEXED:
		return "The log is multiplexed; no direct writes to the physical log are allowed."
	case STATUS_LOG_DEDICATED:
		return "The operation failed because the log is dedicated."
	case STATUS_LOG_ARCHIVE_NOT_IN_PROGRESS:
		return "The operation requires an archive context."
	case STATUS_LOG_ARCHIVE_IN_PROGRESS:
		return "Log archival is in progress."
	case STATUS_LOG_EPHEMERAL:
		return "The operation requires a nonephemeral log, but the log is ephemeral."
	case STATUS_LOG_NOT_ENOUGH_CONTAINERS:
		return "The log must have at least two containers before it can be read from or written to."
	case STATUS_LOG_CLIENT_ALREADY_REGISTERED:
		return "A log client has already registered on the stream."
	case STATUS_LOG_CLIENT_NOT_REGISTERED:
		return "A log client has not been registered on the stream."
	case STATUS_LOG_FULL_HANDLER_IN_PROGRESS:
		return "A request has already been made to handle the log full condition."
	case STATUS_LOG_CONTAINER_READ_FAILED:
		return "The log service encountered an error when attempting to read from a log container."
	case STATUS_LOG_CONTAINER_WRITE_FAILED:
		return "The log service encountered an error when attempting to write to a log container."
	case STATUS_LOG_CONTAINER_OPEN_FAILED:
		return "The log service encountered an error when attempting to open a log container."
	case STATUS_LOG_CONTAINER_STATE_INVALID:
		return "The log service encountered an invalid container state when attempting a requested action."
	case STATUS_LOG_STATE_INVALID:
		return "The log service is not in the correct state to perform a requested action."
	case STATUS_LOG_PINNED:
		return "The log space cannot be reclaimed because the log is pinned."
	case STATUS_LOG_METADATA_FLUSH_FAILED:
		return "The log metadata flush failed."
	case STATUS_LOG_INCONSISTENT_SECURITY:
		return "Security on the log and its containers is inconsistent."
	case STATUS_LOG_APPENDED_FLUSH_FAILED:
		return "Records were appended to the log or reservation changes were made, but the log could not be flushed."
	case STATUS_LOG_PINNED_RESERVATION:
		return "The log is pinned due to reservation consuming most of the log space. Free some reserved records to make space available."
	case STATUS_VIDEO_HUNG_DISPLAY_DRIVER_THREAD:
		return "{Display Driver Stopped Responding} The %hs display driver has stopped working normally. Save your work and reboot the system to restore full display functionality. The next time you reboot the computer, a dialog box will allow you to upload data about this failure to Microsoft."
	case STATUS_FLT_NO_HANDLER_DEFINED:
		return "A handler was not defined by the filter for this operation."
	case STATUS_FLT_CONTEXT_ALREADY_DEFINED:
		return "A context is already defined for this object."
	case STATUS_FLT_INVALID_ASYNCHRONOUS_REQUEST:
		return "Asynchronous requests are not valid for this operation."
	case STATUS_FLT_DISALLOW_FAST_IO:
		return "This is an internal error code used by the filter manager to determine if a fast I/O operation should be forced down the input/output request packet (IRP) path. Minifilters should never return this value."
	case STATUS_FLT_INVALID_NAME_REQUEST:
		return "An invalid name request was made. The name requested cannot be retrieved at this time."
	case STATUS_FLT_NOT_SAFE_TO_POST_OPERATION:
		return "Posting this operation to a worker thread for further processing is not safe at this time because it could lead to a system deadlock."
	case STATUS_FLT_NOT_INITIALIZED:
		return "The Filter Manager was not initialized when a filter tried to register. Make sure that the Filter Manager is loaded as a driver."
	case STATUS_FLT_FILTER_NOT_READY:
		return "The filter is not ready for attachment to volumes because it has not finished initializing (FltStartFiltering has not been called)."
	case STATUS_FLT_POST_OPERATION_CLEANUP:
		return "The filter must clean up any operation-specific context at this time because it is being removed from the system before the operation is completed by the lower drivers."
	case STATUS_FLT_INTERNAL_ERROR:
		return "The Filter Manager had an internal error from which it cannot recover; therefore, the operation has failed. This is usually the result of a filter returning an invalid value from a pre-operation callback."
	case STATUS_FLT_DELETING_OBJECT:
		return "The object specified for this action is in the process of being deleted; therefore, the action requested cannot be completed at this time."
	case STATUS_FLT_MUST_BE_NONPAGED_POOL:
		return "A nonpaged pool must be used for this type of context."
	case STATUS_FLT_DUPLICATE_ENTRY:
		return "A duplicate handler definition has been provided for an operation."
	case STATUS_FLT_CBDQ_DISABLED:
		return "The callback data queue has been disabled."
	case STATUS_FLT_DO_NOT_ATTACH:
		return "Do not attach the filter to the volume at this time."
	case STATUS_FLT_DO_NOT_DETACH:
		return "Do not detach the filter from the volume at this time."
	case STATUS_FLT_INSTANCE_ALTITUDE_COLLISION:
		return "An instance already exists at this altitude on the volume specified."
	case STATUS_FLT_INSTANCE_NAME_COLLISION:
		return "An instance already exists with this name on the volume specified."
	case STATUS_FLT_FILTER_NOT_FOUND:
		return "The system could not find the filter specified."
	case STATUS_FLT_VOLUME_NOT_FOUND:
		return "The system could not find the volume specified."
	case STATUS_FLT_INSTANCE_NOT_FOUND:
		return "The system could not find the instance specified."
	case STATUS_FLT_CONTEXT_ALLOCATION_NOT_FOUND:
		return "No registered context allocation definition was found for the given request."
	case STATUS_FLT_INVALID_CONTEXT_REGISTRATION:
		return "An invalid parameter was specified during context registration."
	case STATUS_FLT_NAME_CACHE_MISS:
		return "The name requested was not found in the Filter Manager name cache and could not be retrieved from the file system."
	case STATUS_FLT_NO_DEVICE_OBJECT:
		return "The requested device object does not exist for the given volume."
	case STATUS_FLT_VOLUME_ALREADY_MOUNTED:
		return "The specified volume is already mounted."
	case STATUS_FLT_ALREADY_ENLISTED:
		return "The specified transaction context is already enlisted in a transaction."
	case STATUS_FLT_CONTEXT_ALREADY_LINKED:
		return "The specified context is already attached to another object."
	case STATUS_FLT_NO_WAITER_FOR_REPLY:
		return "No waiter is present for the filter's reply to this message."
	case STATUS_MONITOR_NO_DESCRIPTOR:
		return "A monitor descriptor could not be obtained."
	case STATUS_MONITOR_UNKNOWN_DESCRIPTOR_FORMAT:
		return "This release does not support the format of the obtained monitor descriptor."
	case STATUS_MONITOR_INVALID_DESCRIPTOR_CHECKSUM:
		return "The checksum of the obtained monitor descriptor is invalid."
	case STATUS_MONITOR_INVALID_STANDARD_TIMING_BLOCK:
		return "The monitor descriptor contains an invalid standard timing block."
	case STATUS_MONITOR_WMI_DATABLOCK_REGISTRATION_FAILED:
		return "WMI data-block registration failed for one of the MSMonitorClass WMI subclasses."
	case STATUS_MONITOR_INVALID_SERIAL_NUMBER_MONDSC_BLOCK:
		return "The provided monitor descriptor block is either corrupted or does not contain the monitor's detailed serial number."
	case STATUS_MONITOR_INVALID_USER_FRIENDLY_MONDSC_BLOCK:
		return "The provided monitor descriptor block is either corrupted or does not contain the monitor's user-friendly name."
	case STATUS_MONITOR_NO_MORE_DESCRIPTOR_DATA:
		return "There is no monitor descriptor data at the specified (offset or size) region."
	case STATUS_MONITOR_INVALID_DETAILED_TIMING_BLOCK:
		return "The monitor descriptor contains an invalid detailed timing block."
	case STATUS_MONITOR_INVALID_MANUFACTURE_DATE:
		return "Monitor descriptor contains invalid manufacture date."
	case STATUS_GRAPHICS_NOT_EXCLUSIVE_MODE_OWNER:
		return "Exclusive mode ownership is needed to create an unmanaged primary allocation."
	case STATUS_GRAPHICS_INSUFFICIENT_DMA_BUFFER:
		return "The driver needs more DMA buffer space to complete the requested operation."
	case STATUS_GRAPHICS_INVALID_DISPLAY_ADAPTER:
		return "The specified display adapter handle is invalid."
	case STATUS_GRAPHICS_ADAPTER_WAS_RESET:
		return "The specified display adapter and all of its state have been reset."
	case STATUS_GRAPHICS_INVALID_DRIVER_MODEL:
		return "The driver stack does not match the expected driver model."
	case STATUS_GRAPHICS_PRESENT_MODE_CHANGED:
		return "Present happened but ended up into the changed desktop mode."
	case STATUS_GRAPHICS_PRESENT_OCCLUDED:
		return "Nothing to present due to desktop occlusion."
	case STATUS_GRAPHICS_PRESENT_DENIED:
		return "Not able to present due to denial of desktop access."
	case STATUS_GRAPHICS_CANNOTCOLORCONVERT:
		return "Not able to present with color conversion."
	case STATUS_GRAPHICS_PRESENT_REDIRECTION_DISABLED:
		return "Present redirection is disabled (desktop windowing management subsystem is off)."
	case STATUS_GRAPHICS_PRESENT_UNOCCLUDED:
		return "Previous exclusive VidPn source owner has released its ownership"
	case STATUS_GRAPHICS_NO_VIDEO_MEMORY:
		return "Not enough video memory is available to complete the operation."
	case STATUS_GRAPHICS_CANT_LOCK_MEMORY:
		return "Could not probe and lock the underlying memory of an allocation."
	case STATUS_GRAPHICS_ALLOCATION_BUSY:
		return "The allocation is currently busy."
	case STATUS_GRAPHICS_TOO_MANY_REFERENCES:
		return "An object being referenced has already reached the maximum reference count and cannot be referenced further."
	case STATUS_GRAPHICS_TRY_AGAIN_LATER:
		return "A problem could not be solved due to an existing condition. Try again later."
	case STATUS_GRAPHICS_TRY_AGAIN_NOW:
		return "A problem could not be solved due to an existing condition. Try again now."
	case STATUS_GRAPHICS_ALLOCATION_INVALID:
		return "The allocation is invalid."
	case STATUS_GRAPHICS_UNSWIZZLING_APERTURE_UNAVAILABLE:
		return "No more unswizzling apertures are currently available."
	case STATUS_GRAPHICS_UNSWIZZLING_APERTURE_UNSUPPORTED:
		return "The current allocation cannot be unswizzled by an aperture."
	case STATUS_GRAPHICS_CANT_EVICT_PINNED_ALLOCATION:
		return "The request failed because a pinned allocation cannot be evicted."
	case STATUS_GRAPHICS_INVALID_ALLOCATION_USAGE:
		return "The allocation cannot be used from its current segment location for the specified operation."
	case STATUS_GRAPHICS_CANT_RENDER_LOCKED_ALLOCATION:
		return "A locked allocation cannot be used in the current command buffer."
	case STATUS_GRAPHICS_ALLOCATION_CLOSED:
		return "The allocation being referenced has been closed permanently."
	case STATUS_GRAPHICS_INVALID_ALLOCATION_INSTANCE:
		return "An invalid allocation instance is being referenced."
	case STATUS_GRAPHICS_INVALID_ALLOCATION_HANDLE:
		return "An invalid allocation handle is being referenced."
	case STATUS_GRAPHICS_WRONG_ALLOCATION_DEVICE:
		return "The allocation being referenced does not belong to the current device."
	case STATUS_GRAPHICS_ALLOCATION_CONTENT_LOST:
		return "The specified allocation lost its content."
	case STATUS_GRAPHICS_GPU_EXCEPTION_ON_DEVICE:
		return "A GPU exception was detected on the given device. The device cannot be scheduled."
	case STATUS_GRAPHICS_INVALID_VIDPN_TOPOLOGY:
		return "The specified VidPN topology is invalid."
	case STATUS_GRAPHICS_VIDPN_TOPOLOGY_NOT_SUPPORTED:
		return "The specified VidPN topology is valid but is not supported by this model of the display adapter."
	case STATUS_GRAPHICS_VIDPN_TOPOLOGY_CURRENTLY_NOT_SUPPORTED:
		return "The specified VidPN topology is valid but is not currently supported by the display adapter due to allocation of its resources."
	case STATUS_GRAPHICS_INVALID_VIDPN:
		return "The specified VidPN handle is invalid."
	case STATUS_GRAPHICS_INVALID_VIDEO_PRESENT_SOURCE:
		return "The specified video present source is invalid."
	case STATUS_GRAPHICS_INVALID_VIDEO_PRESENT_TARGET:
		return "The specified video present target is invalid."
	case STATUS_GRAPHICS_VIDPN_MODALITY_NOT_SUPPORTED:
		return "The specified VidPN modality is not supported (for example, at least two of the pinned modes are not co-functional)."
	case STATUS_GRAPHICS_INVALID_VIDPN_SOURCEMODESET:
		return "The specified VidPN source mode set is invalid."
	case STATUS_GRAPHICS_INVALID_VIDPN_TARGETMODESET:
		return "The specified VidPN target mode set is invalid."
	case STATUS_GRAPHICS_INVALID_FREQUENCY:
		return "The specified video signal frequency is invalid."
	case STATUS_GRAPHICS_INVALID_ACTIVE_REGION:
		return "The specified video signal active region is invalid."
	case STATUS_GRAPHICS_INVALID_TOTAL_REGION:
		return "The specified video signal total region is invalid."
	case STATUS_GRAPHICS_INVALID_VIDEO_PRESENT_SOURCE_MODE:
		return "The specified video present source mode is invalid."
	case STATUS_GRAPHICS_INVALID_VIDEO_PRESENT_TARGET_MODE:
		return "The specified video present target mode is invalid."
	case STATUS_GRAPHICS_PINNED_MODE_MUST_REMAIN_IN_SET:
		return "The pinned mode must remain in the set on the VidPN's co-functional modality enumeration."
	case STATUS_GRAPHICS_PATH_ALREADY_IN_TOPOLOGY:
		return "The specified video present path is already in the VidPN's topology."
	case STATUS_GRAPHICS_MODE_ALREADY_IN_MODESET:
		return "The specified mode is already in the mode set."
	case STATUS_GRAPHICS_INVALID_VIDEOPRESENTSOURCESET:
		return "The specified video present source set is invalid."
	case STATUS_GRAPHICS_INVALID_VIDEOPRESENTTARGETSET:
		return "The specified video present target set is invalid."
	case STATUS_GRAPHICS_SOURCE_ALREADY_IN_SET:
		return "The specified video present source is already in the video present source set."
	case STATUS_GRAPHICS_TARGET_ALREADY_IN_SET:
		return "The specified video present target is already in the video present target set."
	case STATUS_GRAPHICS_INVALID_VIDPN_PRESENT_PATH:
		return "The specified VidPN present path is invalid."
	case STATUS_GRAPHICS_NO_RECOMMENDED_VIDPN_TOPOLOGY:
		return "The miniport has no recommendation for augmenting the specified VidPN's topology."
	case STATUS_GRAPHICS_INVALID_MONITOR_FREQUENCYRANGESET:
		return "The specified monitor frequency range set is invalid."
	case STATUS_GRAPHICS_INVALID_MONITOR_FREQUENCYRANGE:
		return "The specified monitor frequency range is invalid."
	case STATUS_GRAPHICS_FREQUENCYRANGE_NOT_IN_SET:
		return "The specified frequency range is not in the specified monitor frequency range set."
	case STATUS_GRAPHICS_FREQUENCYRANGE_ALREADY_IN_SET:
		return "The specified frequency range is already in the specified monitor frequency range set."
	case STATUS_GRAPHICS_STALE_MODESET:
		return "The specified mode set is stale. Reacquire the new mode set."
	case STATUS_GRAPHICS_INVALID_MONITOR_SOURCEMODESET:
		return "The specified monitor source mode set is invalid."
	case STATUS_GRAPHICS_INVALID_MONITOR_SOURCE_MODE:
		return "The specified monitor source mode is invalid."
	case STATUS_GRAPHICS_NO_RECOMMENDED_FUNCTIONAL_VIDPN:
		return "The miniport does not have a recommendation regarding the request to provide a functional VidPN given the current display adapter configuration."
	case STATUS_GRAPHICS_MODE_ID_MUST_BE_UNIQUE:
		return "The ID of the specified mode is being used by another mode in the set."
	case STATUS_GRAPHICS_EMPTY_ADAPTER_MONITOR_MODE_SUPPORT_INTERSECTION:
		return "The system failed to determine a mode that is supported by both the display adapter and the monitor connected to it."
	case STATUS_GRAPHICS_VIDEO_PRESENT_TARGETS_LESS_THAN_SOURCES:
		return "The number of video present targets must be greater than or equal to the number of video present sources."
	case STATUS_GRAPHICS_PATH_NOT_IN_TOPOLOGY:
		return "The specified present path is not in the VidPN's topology."
	case STATUS_GRAPHICS_ADAPTER_MUST_HAVE_AT_LEAST_ONE_SOURCE:
		return "The display adapter must have at least one video present source."
	case STATUS_GRAPHICS_ADAPTER_MUST_HAVE_AT_LEAST_ONE_TARGET:
		return "The display adapter must have at least one video present target."
	case STATUS_GRAPHICS_INVALID_MONITORDESCRIPTORSET:
		return "The specified monitor descriptor set is invalid."
	case STATUS_GRAPHICS_INVALID_MONITORDESCRIPTOR:
		return "The specified monitor descriptor is invalid."
	case STATUS_GRAPHICS_MONITORDESCRIPTOR_NOT_IN_SET:
		return "The specified descriptor is not in the specified monitor descriptor set."
	case STATUS_GRAPHICS_MONITORDESCRIPTOR_ALREADY_IN_SET:
		return "The specified descriptor is already in the specified monitor descriptor set."
	case STATUS_GRAPHICS_MONITORDESCRIPTOR_ID_MUST_BE_UNIQUE:
		return "The ID of the specified monitor descriptor is being used by another descriptor in the set."
	case STATUS_GRAPHICS_INVALID_VIDPN_TARGET_SUBSET_TYPE:
		return "The specified video present target subset type is invalid."
	case STATUS_GRAPHICS_RESOURCES_NOT_RELATED:
		return "Two or more of the specified resources are not related to each other, as defined by the interface semantics."
	case STATUS_GRAPHICS_SOURCE_ID_MUST_BE_UNIQUE:
		return "The ID of the specified video present source is being used by another source in the set."
	case STATUS_GRAPHICS_TARGET_ID_MUST_BE_UNIQUE:
		return "The ID of the specified video present target is being used by another target in the set."
	case STATUS_GRAPHICS_NO_AVAILABLE_VIDPN_TARGET:
		return "The specified VidPN source cannot be used because there is no available VidPN target to connect it to."
	case STATUS_GRAPHICS_MONITOR_COULD_NOT_BE_ASSOCIATED_WITH_ADAPTER:
		return "The newly arrived monitor could not be associated with a display adapter."
	case STATUS_GRAPHICS_NO_VIDPNMGR:
		return "The particular display adapter does not have an associated VidPN manager."
	case STATUS_GRAPHICS_NO_ACTIVE_VIDPN:
		return "The VidPN manager of the particular display adapter does not have an active VidPN."
	case STATUS_GRAPHICS_STALE_VIDPN_TOPOLOGY:
		return "The specified VidPN topology is stale; obtain the new topology."
	case STATUS_GRAPHICS_MONITOR_NOT_CONNECTED:
		return "No monitor is connected on the specified video present target."
	case STATUS_GRAPHICS_SOURCE_NOT_IN_TOPOLOGY:
		return "The specified source is not part of the specified VidPN's topology."
	case STATUS_GRAPHICS_INVALID_PRIMARYSURFACE_SIZE:
		return "The specified primary surface size is invalid."
	case STATUS_GRAPHICS_INVALID_VISIBLEREGION_SIZE:
		return "The specified visible region size is invalid."
	case STATUS_GRAPHICS_INVALID_STRIDE:
		return "The specified stride is invalid."
	case STATUS_GRAPHICS_INVALID_PIXELFORMAT:
		return "The specified pixel format is invalid."
	case STATUS_GRAPHICS_INVALID_COLORBASIS:
		return "The specified color basis is invalid."
	case STATUS_GRAPHICS_INVALID_PIXELVALUEACCESSMODE:
		return "The specified pixel value access mode is invalid."
	case STATUS_GRAPHICS_TARGET_NOT_IN_TOPOLOGY:
		return "The specified target is not part of the specified VidPN's topology."
	case STATUS_GRAPHICS_NO_DISPLAY_MODE_MANAGEMENT_SUPPORT:
		return "Failed to acquire the display mode management interface."
	case STATUS_GRAPHICS_VIDPN_SOURCE_IN_USE:
		return "The specified VidPN source is already owned by a DMM client and cannot be used until that client releases it."
	case STATUS_GRAPHICS_CANT_ACCESS_ACTIVE_VIDPN:
		return "The specified VidPN is active and cannot be accessed."
	case STATUS_GRAPHICS_INVALID_PATH_IMPORTANCE_ORDINAL:
		return "The specified VidPN's present path importance ordinal is invalid."
	case STATUS_GRAPHICS_INVALID_PATH_CONTENT_GEOMETRY_TRANSFORMATION:
		return "The specified VidPN's present path content geometry transformation is invalid."
	case STATUS_GRAPHICS_PATH_CONTENT_GEOMETRY_TRANSFORMATION_NOT_SUPPORTED:
		return "The specified content geometry transformation is not supported on the respective VidPN present path."
	case STATUS_GRAPHICS_INVALID_GAMMA_RAMP:
		return "The specified gamma ramp is invalid."
	case STATUS_GRAPHICS_GAMMA_RAMP_NOT_SUPPORTED:
		return "The specified gamma ramp is not supported on the respective VidPN present path."
	case STATUS_GRAPHICS_MULTISAMPLING_NOT_SUPPORTED:
		return "Multisampling is not supported on the respective VidPN present path."
	case STATUS_GRAPHICS_MODE_NOT_IN_MODESET:
		return "The specified mode is not in the specified mode set."
	case STATUS_GRAPHICS_INVALID_VIDPN_TOPOLOGY_RECOMMENDATION_REASON:
		return "The specified VidPN topology recommendation reason is invalid."
	case STATUS_GRAPHICS_INVALID_PATH_CONTENT_TYPE:
		return "The specified VidPN present path content type is invalid."
	case STATUS_GRAPHICS_INVALID_COPYPROTECTION_TYPE:
		return "The specified VidPN present path copy protection type is invalid."
	case STATUS_GRAPHICS_UNASSIGNED_MODESET_ALREADY_EXISTS:
		return "Only one unassigned mode set can exist at any one time for a particular VidPN source or target."
	case STATUS_GRAPHICS_INVALID_SCANLINE_ORDERING:
		return "The specified scan line ordering type is invalid."
	case STATUS_GRAPHICS_TOPOLOGY_CHANGES_NOT_ALLOWED:
		return "The topology changes are not allowed for the specified VidPN."
	case STATUS_GRAPHICS_NO_AVAILABLE_IMPORTANCE_ORDINALS:
		return "All available importance ordinals are being used in the specified topology."
	case STATUS_GRAPHICS_INCOMPATIBLE_PRIVATE_FORMAT:
		return "The specified primary surface has a different private-format attribute than the current primary surface."
	case STATUS_GRAPHICS_INVALID_MODE_PRUNING_ALGORITHM:
		return "The specified mode-pruning algorithm is invalid."
	case STATUS_GRAPHICS_INVALID_MONITOR_CAPABILITY_ORIGIN:
		return "The specified monitor-capability origin is invalid."
	case STATUS_GRAPHICS_INVALID_MONITOR_FREQUENCYRANGE_CONSTRAINT:
		return "The specified monitor-frequency range constraint is invalid."
	case STATUS_GRAPHICS_MAX_NUM_PATHS_REACHED:
		return "The maximum supported number of present paths has been reached."
	case STATUS_GRAPHICS_CANCEL_VIDPN_TOPOLOGY_AUGMENTATION:
		return "The miniport requested that augmentation be canceled for the specified source of the specified VidPN's topology."
	case STATUS_GRAPHICS_INVALID_CLIENT_TYPE:
		return "The specified client type was not recognized."
	case STATUS_GRAPHICS_CLIENTVIDPN_NOT_SET:
		return "The client VidPN is not set on this adapter (for example, no user mode-initiated mode changes have taken place on this adapter)."
	case STATUS_GRAPHICS_SPECIFIED_CHILD_ALREADY_CONNECTED:
		return "The specified display adapter child device already has an external device connected to it."
	case STATUS_GRAPHICS_CHILD_DESCRIPTOR_NOT_SUPPORTED:
		return "The display adapter child device does not support reporting a descriptor."
	case STATUS_GRAPHICS_NOT_A_LINKED_ADAPTER:
		return "The display adapter is not linked to any other adapters."
	case STATUS_GRAPHICS_LEADLINK_NOT_ENUMERATED:
		return "The lead adapter in a linked configuration was not enumerated yet."
	case STATUS_GRAPHICS_CHAINLINKS_NOT_ENUMERATED:
		return "Some chain adapters in a linked configuration have not yet been enumerated."
	case STATUS_GRAPHICS_ADAPTER_CHAIN_NOT_READY:
		return "The chain of linked adapters is not ready to start because of an unknown failure."
	case STATUS_GRAPHICS_CHAINLINKS_NOT_STARTED:
		return "An attempt was made to start a lead link display adapter when the chain links had not yet started."
	case STATUS_GRAPHICS_CHAINLINKS_NOT_POWERED_ON:
		return "An attempt was made to turn on a lead link display adapter when the chain links were turned off."
	case STATUS_GRAPHICS_INCONSISTENT_DEVICE_LINK_STATE:
		return "The adapter link was found in an inconsistent state. Not all adapters are in an expected PNP/power state."
	case STATUS_GRAPHICS_NOT_POST_DEVICE_DRIVER:
		return "The driver trying to start is not the same as the driver for the posted display adapter."
	case STATUS_GRAPHICS_ADAPTER_ACCESS_NOT_EXCLUDED:
		return "An operation is being attempted that requires the display adapter to be in a quiescent state."
	case STATUS_GRAPHICS_OPM_NOT_SUPPORTED:
		return "The driver does not support OPM."
	case STATUS_GRAPHICS_COPP_NOT_SUPPORTED:
		return "The driver does not support COPP."
	case STATUS_GRAPHICS_UAB_NOT_SUPPORTED:
		return "The driver does not support UAB."
	case STATUS_GRAPHICS_OPM_INVALID_ENCRYPTED_PARAMETERS:
		return "The specified encrypted parameters are invalid."
	case STATUS_GRAPHICS_OPM_PARAMETER_ARRAY_TOO_SMALL:
		return "An array passed to a function cannot hold all of the data that the function wants to put in it."
	case STATUS_GRAPHICS_OPM_NO_PROTECTED_OUTPUTS_EXIST:
		return "The GDI display device passed to this function does not have any active protected outputs."
	case STATUS_GRAPHICS_PVP_NO_DISPLAY_DEVICE_CORRESPONDS_TO_NAME:
		return "The PVP cannot find an actual GDI display device that corresponds to the passed-in GDI display device name."
	case STATUS_GRAPHICS_PVP_DISPLAY_DEVICE_NOT_ATTACHED_TO_DESKTOP:
		return "This function failed because the GDI display device passed to it was not attached to the Windows desktop."
	case STATUS_GRAPHICS_PVP_MIRRORING_DEVICES_NOT_SUPPORTED:
		return "The PVP does not support mirroring display devices because they do not have any protected outputs."
	case STATUS_GRAPHICS_OPM_INVALID_POINTER:
		return "The function failed because an invalid pointer parameter was passed to it. A pointer parameter is invalid if it is null, is not correctly aligned, or it points to an invalid address or a kernel mode address."
	case STATUS_GRAPHICS_OPM_INTERNAL_ERROR:
		return "An internal error caused an operation to fail."
	case STATUS_GRAPHICS_OPM_INVALID_HANDLE:
		return "The function failed because the caller passed in an invalid OPM user-mode handle."
	case STATUS_GRAPHICS_PVP_NO_MONITORS_CORRESPOND_TO_DISPLAY_DEVICE:
		return "This function failed because the GDI device passed to it did not have any monitors associated with it."
	case STATUS_GRAPHICS_PVP_INVALID_CERTIFICATE_LENGTH:
		return "A certificate could not be returned because the certificate buffer passed to the function was too small."
	case STATUS_GRAPHICS_OPM_SPANNING_MODE_ENABLED:
		return "DxgkDdiOpmCreateProtectedOutput() could not create a protected output because the video present yarget is in spanning mode."
	case STATUS_GRAPHICS_OPM_THEATER_MODE_ENABLED:
		return "DxgkDdiOpmCreateProtectedOutput() could not create a protected output because the video present target is in theater mode."
	case STATUS_GRAPHICS_PVP_HFS_FAILED:
		return "The function call failed because the display adapter's hardware functionality scan (HFS) failed to validate the graphics hardware."
	case STATUS_GRAPHICS_OPM_INVALID_SRM:
		return "The HDCP SRM passed to this function did not comply with section 5 of the HDCP 1.1 specification."
	case STATUS_GRAPHICS_OPM_OUTPUT_DOES_NOT_SUPPORT_HDCP:
		return "The protected output cannot enable the HDCP system because it does not support it."
	case STATUS_GRAPHICS_OPM_OUTPUT_DOES_NOT_SUPPORT_ACP:
		return "The protected output cannot enable analog copy protection because it does not support it."
	case STATUS_GRAPHICS_OPM_OUTPUT_DOES_NOT_SUPPORT_CGMSA:
		return "The protected output cannot enable the CGMS-A protection technology because it does not support it."
	case STATUS_GRAPHICS_OPM_HDCP_SRM_NEVER_SET:
		return "DxgkDdiOPMGetInformation() cannot return the version of the SRM being used because the application never successfully passed an SRM to the protected output."
	case STATUS_GRAPHICS_OPM_RESOLUTION_TOO_HIGH:
		return "DxgkDdiOPMConfigureProtectedOutput() cannot enable the specified output protection technology because the output's screen resolution is too high."
	case STATUS_GRAPHICS_OPM_ALL_HDCP_HARDWARE_ALREADY_IN_USE:
		return "DxgkDdiOPMConfigureProtectedOutput() cannot enable HDCP because other physical outputs are using the display adapter's HDCP hardware."
	case STATUS_GRAPHICS_OPM_PROTECTED_OUTPUT_NO_LONGER_EXISTS:
		return "The operating system asynchronously destroyed this OPM-protected output because the operating system state changed. This error typically occurs because the monitor PDO associated with this protected output was removed or stopped, the protected output's session became a nonconsole session, or the protected output's desktop became inactive."
	case STATUS_GRAPHICS_OPM_SESSION_TYPE_CHANGE_IN_PROGRESS:
		return "OPM functions cannot be called when a session is changing its type. Three types of sessions currently exist: console, disconnected, and remote (RDP or ICA)."
	case STATUS_GRAPHICS_OPM_PROTECTED_OUTPUT_DOES_NOT_HAVE_COPP_SEMANTICS:
		return "The DxgkDdiOPMGetCOPPCompatibleInformation, DxgkDdiOPMGetInformation, or DxgkDdiOPMConfigureProtectedOutput function failed. This error is returned only if a protected output has OPM semantics. DxgkDdiOPMGetCOPPCompatibleInformation always returns this error if a protected output has OPM semantics.DxgkDdiOPMGetInformation returns this error code if the caller requested COPP-specific information.DxgkDdiOPMConfigureProtectedOutput returns this error when the caller tries to use a COPP-specific command."
	case STATUS_GRAPHICS_OPM_INVALID_INFORMATION_REQUEST:
		return "The DxgkDdiOPMGetInformation and DxgkDdiOPMGetCOPPCompatibleInformation functions return this error code if the passed-in sequence number is not the expected sequence number or the passed-in OMAC value is invalid."
	case STATUS_GRAPHICS_OPM_DRIVER_INTERNAL_ERROR:
		return "The function failed because an unexpected error occurred inside a display driver."
	case STATUS_GRAPHICS_OPM_PROTECTED_OUTPUT_DOES_NOT_HAVE_OPM_SEMANTICS:
		return "The DxgkDdiOPMGetCOPPCompatibleInformation, DxgkDdiOPMGetInformation, or DxgkDdiOPMConfigureProtectedOutput function failed. This error is returned only if a protected output has COPP semantics. DxgkDdiOPMGetCOPPCompatibleInformation returns this error code if the caller requested OPM-specific information.DxgkDdiOPMGetInformation always returns this error if a protected output has COPP semantics.DxgkDdiOPMConfigureProtectedOutput returns this error when the caller tries to use an OPM-specific command."
	case STATUS_GRAPHICS_OPM_SIGNALING_NOT_SUPPORTED:
		return "The DxgkDdiOPMGetCOPPCompatibleInformation and DxgkDdiOPMConfigureProtectedOutput functions return this error if the display driver does not support the DXGKMDT_OPM_GET_ACP_AND_CGMSA_SIGNALING and DXGKMDT_OPM_SET_ACP_AND_CGMSA_SIGNALING GUIDs."
	case STATUS_GRAPHICS_OPM_INVALID_CONFIGURATION_REQUEST:
		return "The DxgkDdiOPMConfigureProtectedOutput function returns this error code if the passed-in sequence number is not the expected sequence number or the passed-in OMAC value is invalid."
	case STATUS_GRAPHICS_I2C_NOT_SUPPORTED:
		return "The monitor connected to the specified video output does not have an I2C bus."
	case STATUS_GRAPHICS_I2C_DEVICE_DOES_NOT_EXIST:
		return "No device on the I2C bus has the specified address."
	case STATUS_GRAPHICS_I2C_ERROR_TRANSMITTING_DATA:
		return "An error occurred while transmitting data to the device on the I2C bus."
	case STATUS_GRAPHICS_I2C_ERROR_RECEIVING_DATA:
		return "An error occurred while receiving data from the device on the I2C bus."
	case STATUS_GRAPHICS_DDCCI_VCP_NOT_SUPPORTED:
		return "The monitor does not support the specified VCP code."
	case STATUS_GRAPHICS_DDCCI_INVALID_DATA:
		return "The data received from the monitor is invalid."
	case STATUS_GRAPHICS_DDCCI_MONITOR_RETURNED_INVALID_TIMING_STATUS_BYTE:
		return "A function call failed because a monitor returned an invalid timing status byte when the operating system used the DDC/CI get timing report and timing message command to get a timing report from a monitor."
	case STATUS_GRAPHICS_DDCCI_INVALID_CAPABILITIES_STRING:
		return "A monitor returned a DDC/CI capabilities string that did not comply with the ACCESS.bus 3.0, DDC/CI 1.1, or MCCS 2 Revision 1 specification."
	case STATUS_GRAPHICS_MCA_INTERNAL_ERROR:
		return "An internal error caused an operation to fail."
	case STATUS_GRAPHICS_DDCCI_INVALID_MESSAGE_COMMAND:
		return "An operation failed because a DDC/CI message had an invalid value in its command field."
	case STATUS_GRAPHICS_DDCCI_INVALID_MESSAGE_LENGTH:
		return "This error occurred because a DDC/CI message had an invalid value in its length field."
	case STATUS_GRAPHICS_DDCCI_INVALID_MESSAGE_CHECKSUM:
		return "This error occurred because the value in a DDC/CI message's checksum field did not match the message's computed checksum value. This error implies that the data was corrupted while it was being transmitted from a monitor to a computer."
	case STATUS_GRAPHICS_INVALID_PHYSICAL_MONITOR_HANDLE:
		return "This function failed because an invalid monitor handle was passed to it."
	case STATUS_GRAPHICS_MONITOR_NO_LONGER_EXISTS:
		return "The operating system asynchronously destroyed the monitor that corresponds to this handle because the operating system's state changed. This error typically occurs because the monitor PDO associated with this handle was removed or stopped, or a display mode change occurred. A display mode change occurs when Windows sends a WM_DISPLAYCHANGE message to applications."
	case STATUS_GRAPHICS_ONLY_CONSOLE_SESSION_SUPPORTED:
		return "This function can be used only if a program is running in the local console session. It cannot be used if a program is running on a remote desktop session or on a terminal server session."
	case STATUS_GRAPHICS_NO_DISPLAY_DEVICE_CORRESPONDS_TO_NAME:
		return "This function cannot find an actual GDI display device that corresponds to the specified GDI display device name."
	case STATUS_GRAPHICS_DISPLAY_DEVICE_NOT_ATTACHED_TO_DESKTOP:
		return "The function failed because the specified GDI display device was not attached to the Windows desktop."
	case STATUS_GRAPHICS_MIRRORING_DEVICES_NOT_SUPPORTED:
		return "This function does not support GDI mirroring display devices because GDI mirroring display devices do not have any physical monitors associated with them."
	case STATUS_GRAPHICS_INVALID_POINTER:
		return "The function failed because an invalid pointer parameter was passed to it. A pointer parameter is invalid if it is null, is not correctly aligned, or points to an invalid address or to a kernel mode address."
	case STATUS_GRAPHICS_NO_MONITORS_CORRESPOND_TO_DISPLAY_DEVICE:
		return "This function failed because the GDI device passed to it did not have a monitor associated with it."
	case STATUS_GRAPHICS_PARAMETER_ARRAY_TOO_SMALL:
		return "An array passed to the function cannot hold all of the data that the function must copy into the array."
	case STATUS_GRAPHICS_INTERNAL_ERROR:
		return "An internal error caused an operation to fail."
	case STATUS_GRAPHICS_SESSION_TYPE_CHANGE_IN_PROGRESS:
		return "The function failed because the current session is changing its type. This function cannot be called when the current session is changing its type. Three types of sessions currently exist: console, disconnected, and remote (RDP or ICA)."
	case STATUS_FVE_LOCKED_VOLUME:
		return "The volume must be unlocked before it can be used."
	case STATUS_FVE_NOT_ENCRYPTED:
		return "The volume is fully decrypted and no key is available."
	case STATUS_FVE_BAD_INFORMATION:
		return "The control block for the encrypted volume is not valid."
	case STATUS_FVE_TOO_SMALL:
		return "Not enough free space remains on the volume to allow encryption."
	case STATUS_FVE_FAILED_WRONG_FS:
		return "The partition cannot be encrypted because the file system is not supported."
	case STATUS_FVE_FAILED_BAD_FS:
		return "The file system is inconsistent. Run the Check Disk utility."
	case STATUS_FVE_FS_NOT_EXTENDED:
		return "The file system does not extend to the end of the volume."
	case STATUS_FVE_FS_MOUNTED:
		return "This operation cannot be performed while a file system is mounted on the volume."
	case STATUS_FVE_NO_LICENSE:
		return "BitLocker Drive Encryption is not included with this version of Windows."
	case STATUS_FVE_ACTION_NOT_ALLOWED:
		return "The requested action was denied by the FVE control engine."
	case STATUS_FVE_BAD_DATA:
		return "The data supplied is malformed."
	case STATUS_FVE_VOLUME_NOT_BOUND:
		return "The volume is not bound to the system."
	case STATUS_FVE_NOT_DATA_VOLUME:
		return "The volume specified is not a data volume."
	case STATUS_FVE_CONV_READ_ERROR:
		return "A read operation failed while converting the volume."
	case STATUS_FVE_CONV_WRITE_ERROR:
		return "A write operation failed while converting the volume."
	case STATUS_FVE_OVERLAPPED_UPDATE:
		return "The control block for the encrypted volume was updated by another thread. Try again."
	case STATUS_FVE_FAILED_SECTOR_SIZE:
		return "The volume encryption algorithm cannot be used on this sector size."
	case STATUS_FVE_FAILED_AUTHENTICATION:
		return "BitLocker recovery authentication failed."
	case STATUS_FVE_NOT_OS_VOLUME:
		return "The volume specified is not the boot operating system volume."
	case STATUS_FVE_KEYFILE_NOT_FOUND:
		return "The BitLocker startup key or recovery password could not be read from external media."
	case STATUS_FVE_KEYFILE_INVALID:
		return "The BitLocker startup key or recovery password file is corrupt or invalid."
	case STATUS_FVE_KEYFILE_NO_VMK:
		return "The BitLocker encryption key could not be obtained from the startup key or the recovery password."
	case STATUS_FVE_TPM_DISABLED:
		return "The TPM is disabled."
	case STATUS_FVE_TPM_SRK_AUTH_NOT_ZERO:
		return "The authorization data for the SRK of the TPM is not zero."
	case STATUS_FVE_TPM_INVALID_PCR:
		return "The system boot information changed or the TPM locked out access to BitLocker encryption keys until the computer is restarted."
	case STATUS_FVE_TPM_NO_VMK:
		return "The BitLocker encryption key could not be obtained from the TPM."
	case STATUS_FVE_PIN_INVALID:
		return "The BitLocker encryption key could not be obtained from the TPM and PIN."
	case STATUS_FVE_AUTH_INVALID_APPLICATION:
		return "A boot application hash does not match the hash computed when BitLocker was turned on."
	case STATUS_FVE_AUTH_INVALID_CONFIG:
		return "The Boot Configuration Data (BCD) settings are not supported or have changed because BitLocker was enabled."
	case STATUS_FVE_DEBUGGER_ENABLED:
		return "Boot debugging is enabled. Run Windows Boot Configuration Data Store Editor (bcdedit.exe) to turn it off."
	case STATUS_FVE_DRY_RUN_FAILED:
		return "The BitLocker encryption key could not be obtained."
	case STATUS_FVE_BAD_METADATA_POINTER:
		return "The metadata disk region pointer is incorrect."
	case STATUS_FVE_OLD_METADATA_COPY:
		return "The backup copy of the metadata is out of date."
	case STATUS_FVE_REBOOT_REQUIRED:
		return "No action was taken because a system restart is required."
	case STATUS_FVE_RAW_ACCESS:
		return "No action was taken because BitLocker Drive Encryption is in RAW access mode."
	case STATUS_FVE_RAW_BLOCKED:
		return "BitLocker Drive Encryption cannot enter RAW access mode for this volume."
	case STATUS_FVE_NO_FEATURE_LICENSE:
		return "This feature of BitLocker Drive Encryption is not included with this version of Windows."
	case STATUS_FVE_POLICY_USER_DISABLE_RDV_NOT_ALLOWED:
		return "Group policy does not permit turning off BitLocker Drive Encryption on roaming data volumes."
	case STATUS_FVE_CONV_RECOVERY_FAILED:
		return "Bitlocker Drive Encryption failed to recover from aborted conversion. This could be due to either all conversion logs being corrupted or the media being write-protected."
	case STATUS_FVE_VIRTUALIZED_SPACE_TOO_BIG:
		return "The requested virtualization size is too big."
	case STATUS_FVE_VOLUME_TOO_SMALL:
		return "The drive is too small to be protected using BitLocker Drive Encryption."
	case STATUS_FWP_CALLOUT_NOT_FOUND:
		return "The callout does not exist."
	case STATUS_FWP_CONDITION_NOT_FOUND:
		return "The filter condition does not exist."
	case STATUS_FWP_FILTER_NOT_FOUND:
		return "The filter does not exist."
	case STATUS_FWP_LAYER_NOT_FOUND:
		return "The layer does not exist."
	case STATUS_FWP_PROVIDER_NOT_FOUND:
		return "The provider does not exist."
	case STATUS_FWP_PROVIDER_CONTEXT_NOT_FOUND:
		return "The provider context does not exist."
	case STATUS_FWP_SUBLAYER_NOT_FOUND:
		return "The sublayer does not exist."
	case STATUS_FWP_NOT_FOUND:
		return "The object does not exist."
	case STATUS_FWP_ALREADY_EXISTS:
		return "An object with that GUID or LUID already exists."
	case STATUS_FWP_IN_USE:
		return "The object is referenced by other objects and cannot be deleted."
	case STATUS_FWP_DYNAMIC_SESSION_IN_PROGRESS:
		return "The call is not allowed from within a dynamic session."
	case STATUS_FWP_WRONG_SESSION:
		return "The call was made from the wrong session and cannot be completed."
	case STATUS_FWP_NO_TXN_IN_PROGRESS:
		return "The call must be made from within an explicit transaction."
	case STATUS_FWP_TXN_IN_PROGRESS:
		return "The call is not allowed from within an explicit transaction."
	case STATUS_FWP_TXN_ABORTED:
		return "The explicit transaction has been forcibly canceled."
	case STATUS_FWP_SESSION_ABORTED:
		return "The session has been canceled."
	case STATUS_FWP_INCOMPATIBLE_TXN:
		return "The call is not allowed from within a read-only transaction."
	case STATUS_FWP_TIMEOUT:
		return "The call timed out while waiting to acquire the transaction lock."
	case STATUS_FWP_NET_EVENTS_DISABLED:
		return "The collection of network diagnostic events is disabled."
	case STATUS_FWP_INCOMPATIBLE_LAYER:
		return "The operation is not supported by the specified layer."
	case STATUS_FWP_KM_CLIENTS_ONLY:
		return "The call is allowed for kernel-mode callers only."
	case STATUS_FWP_LIFETIME_MISMATCH:
		return "The call tried to associate two objects with incompatible lifetimes."
	case STATUS_FWP_BUILTIN_OBJECT:
		return "The object is built-in and cannot be deleted."
	case STATUS_FWP_TOO_MANY_BOOTTIME_FILTERS:
		return "The maximum number of boot-time filters has been reached."
	case STATUS_FWP_NOTIFICATION_DROPPED:
		return "A notification could not be delivered because a message queue has reached maximum capacity."
	case STATUS_FWP_TRAFFIC_MISMATCH:
		return "The traffic parameters do not match those for the security association context."
	case STATUS_FWP_INCOMPATIBLE_SA_STATE:
		return "The call is not allowed for the current security association state."
	case STATUS_FWP_NULL_POINTER:
		return "A required pointer is null."
	case STATUS_FWP_INVALID_ENUMERATOR:
		return "An enumerator is not valid."
	case STATUS_FWP_INVALID_FLAGS:
		return "The flags field contains an invalid value."
	case STATUS_FWP_INVALID_NET_MASK:
		return "A network mask is not valid."
	case STATUS_FWP_INVALID_RANGE:
		return "An FWP_RANGE is not valid."
	case STATUS_FWP_INVALID_INTERVAL:
		return "The time interval is not valid."
	case STATUS_FWP_ZERO_LENGTH_ARRAY:
		return "An array that must contain at least one element has a zero length."
	case STATUS_FWP_NULL_DISPLAY_NAME:
		return "The displayData.name field cannot be null."
	case STATUS_FWP_INVALID_ACTION_TYPE:
		return "The action type is not one of the allowed action types for a filter."
	case STATUS_FWP_INVALID_WEIGHT:
		return "The filter weight is not valid."
	case STATUS_FWP_MATCH_TYPE_MISMATCH:
		return "A filter condition contains a match type that is not compatible with the operands."
	case STATUS_FWP_TYPE_MISMATCH:
		return "An FWP_VALUE or FWPM_CONDITION_VALUE is of the wrong type."
	case STATUS_FWP_OUT_OF_BOUNDS:
		return "An integer value is outside the allowed range."
	case STATUS_FWP_RESERVED:
		return "A reserved field is nonzero."
	case STATUS_FWP_DUPLICATE_CONDITION:
		return "A filter cannot contain multiple conditions operating on a single field."
	case STATUS_FWP_DUPLICATE_KEYMOD:
		return "A policy cannot contain the same keying module more than once."
	case STATUS_FWP_ACTION_INCOMPATIBLE_WITH_LAYER:
		return "The action type is not compatible with the layer."
	case STATUS_FWP_ACTION_INCOMPATIBLE_WITH_SUBLAYER:
		return "The action type is not compatible with the sublayer."
	case STATUS_FWP_CONTEXT_INCOMPATIBLE_WITH_LAYER:
		return "The raw context or the provider context is not compatible with the layer."
	case STATUS_FWP_CONTEXT_INCOMPATIBLE_WITH_CALLOUT:
		return "The raw context or the provider context is not compatible with the callout."
	case STATUS_FWP_INCOMPATIBLE_AUTH_METHOD:
		return "The authentication method is not compatible with the policy type."
	case STATUS_FWP_INCOMPATIBLE_DH_GROUP:
		return "The Diffie-Hellman group is not compatible with the policy type."
	case STATUS_FWP_EM_NOT_SUPPORTED:
		return "An IKE policy cannot contain an Extended Mode policy."
	case STATUS_FWP_NEVER_MATCH:
		return "The enumeration template or subscription will never match any objects."
	case STATUS_FWP_PROVIDER_CONTEXT_MISMATCH:
		return "The provider context is of the wrong type."
	case STATUS_FWP_INVALID_PARAMETER:
		return "The parameter is incorrect."
	case STATUS_FWP_TOO_MANY_SUBLAYERS:
		return "The maximum number of sublayers has been reached."
	case STATUS_FWP_CALLOUT_NOTIFICATION_FAILED:
		return "The notification function for a callout returned an error."
	case STATUS_FWP_INCOMPATIBLE_AUTH_CONFIG:
		return "The IPsec authentication configuration is not compatible with the authentication type."
	case STATUS_FWP_INCOMPATIBLE_CIPHER_CONFIG:
		return "The IPsec cipher configuration is not compatible with the cipher type."
	case STATUS_FWP_DUPLICATE_AUTH_METHOD:
		return "A policy cannot contain the same auth method more than once."
	case STATUS_FWP_TCPIP_NOT_READY:
		return "The TCP/IP stack is not ready."
	case STATUS_FWP_INJECT_HANDLE_CLOSING:
		return "The injection handle is being closed by another thread."
	case STATUS_FWP_INJECT_HANDLE_STALE:
		return "The injection handle is stale."
	case STATUS_FWP_CANNOT_PEND:
		return "The classify cannot be pended."
	case STATUS_NDIS_CLOSING:
		return "The binding to the network interface is being closed."
	case STATUS_NDIS_BAD_VERSION:
		return "An invalid version was specified."
	case STATUS_NDIS_BAD_CHARACTERISTICS:
		return "An invalid characteristics table was used."
	case STATUS_NDIS_ADAPTER_NOT_FOUND:
		return "Failed to find the network interface or the network interface is not ready."
	case STATUS_NDIS_OPEN_FAILED:
		return "Failed to open the network interface."
	case STATUS_NDIS_DEVICE_FAILED:
		return "The network interface has encountered an internal unrecoverable failure."
	case STATUS_NDIS_MULTICAST_FULL:
		return "The multicast list on the network interface is full."
	case STATUS_NDIS_MULTICAST_EXISTS:
		return "An attempt was made to add a duplicate multicast address to the list."
	case STATUS_NDIS_MULTICAST_NOT_FOUND:
		return "At attempt was made to remove a multicast address that was never added."
	case STATUS_NDIS_REQUEST_ABORTED:
		return "The network interface aborted the request."
	case STATUS_NDIS_RESET_IN_PROGRESS:
		return "The network interface cannot process the request because it is being reset."
	case STATUS_NDIS_INVALID_PACKET:
		return "An attempt was made to send an invalid packet on a network interface."
	case STATUS_NDIS_INVALID_DEVICE_REQUEST:
		return "The specified request is not a valid operation for the target device."
	case STATUS_NDIS_ADAPTER_NOT_READY:
		return "The network interface is not ready to complete this operation."
	case STATUS_NDIS_INVALID_LENGTH:
		return "The length of the buffer submitted for this operation is not valid."
	case STATUS_NDIS_INVALID_DATA:
		return "The data used for this operation is not valid."
	case STATUS_NDIS_BUFFER_TOO_SHORT:
		return "The length of the submitted buffer for this operation is too small."
	case STATUS_NDIS_INVALID_OID:
		return "The network interface does not support this object identifier."
	case STATUS_NDIS_ADAPTER_REMOVED:
		return "The network interface has been removed."
	case STATUS_NDIS_UNSUPPORTED_MEDIA:
		return "The network interface does not support this media type."
	case STATUS_NDIS_GROUP_ADDRESS_IN_USE:
		return "An attempt was made to remove a token ring group address that is in use by other components."
	case STATUS_NDIS_FILE_NOT_FOUND:
		return "An attempt was made to map a file that cannot be found."
	case STATUS_NDIS_ERROR_READING_FILE:
		return "An error occurred while NDIS tried to map the file."
	case STATUS_NDIS_ALREADY_MAPPED:
		return "An attempt was made to map a file that is already mapped."
	case STATUS_NDIS_RESOURCE_CONFLICT:
		return "An attempt to allocate a hardware resource failed because the resource is used by another component."
	case STATUS_NDIS_MEDIA_DISCONNECTED:
		return "The I/O operation failed because the network media is disconnected or the wireless access point is out of range."
	case STATUS_NDIS_INVALID_ADDRESS:
		return "The network address used in the request is invalid."
	case STATUS_NDIS_PAUSED:
		return "The offload operation on the network interface has been paused."
	case STATUS_NDIS_INTERFACE_NOT_FOUND:
		return "The network interface was not found."
	case STATUS_NDIS_UNSUPPORTED_REVISION:
		return "The revision number specified in the structure is not supported."
	case STATUS_NDIS_INVALID_PORT:
		return "The specified port does not exist on this network interface."
	case STATUS_NDIS_INVALID_PORT_STATE:
		return "The current state of the specified port on this network interface does not support the requested operation."
	case STATUS_NDIS_LOW_POWER_STATE:
		return "The miniport adapter is in a lower power state."
	case STATUS_NDIS_NOT_SUPPORTED:
		return "The network interface does not support this request."
	case STATUS_NDIS_OFFLOAD_POLICY:
		return "The TCP connection is not offloadable because of a local policy setting."
	case STATUS_NDIS_OFFLOAD_CONNECTION_REJECTED:
		return "The TCP connection is not offloadable by the Chimney offload target."
	case STATUS_NDIS_OFFLOAD_PATH_REJECTED:
		return "The IP Path object is not in an offloadable state."
	case STATUS_NDIS_DOT11_AUTO_CONFIG_ENABLED:
		return "The wireless LAN interface is in auto-configuration mode and does not support the requested parameter change operation."
	case STATUS_NDIS_DOT11_MEDIA_IN_USE:
		return "The wireless LAN interface is busy and cannot perform the requested operation."
	case STATUS_NDIS_DOT11_POWER_STATE_INVALID:
		return "The wireless LAN interface is power down and does not support the requested operation."
	case STATUS_NDIS_PM_WOL_PATTERN_LIST_FULL:
		return "The list of wake on LAN patterns is full."
	case STATUS_NDIS_PM_PROTOCOL_OFFLOAD_LIST_FULL:
		return "The list of low power protocol offloads is full."
	case STATUS_IPSEC_BAD_SPI:
		return "The SPI in the packet does not match a valid IPsec SA."
	case STATUS_IPSEC_SA_LIFETIME_EXPIRED:
		return "The packet was received on an IPsec SA whose lifetime has expired."
	case STATUS_IPSEC_WRONG_SA:
		return "The packet was received on an IPsec SA that does not match the packet characteristics."
	case STATUS_IPSEC_REPLAY_CHECK_FAILED:
		return "The packet sequence number replay check failed."
	case STATUS_IPSEC_INVALID_PACKET:
		return "The IPsec header and/or trailer in the packet is invalid."
	case STATUS_IPSEC_INTEGRITY_CHECK_FAILED:
		return "The IPsec integrity check failed."
	case STATUS_IPSEC_CLEAR_TEXT_DROP:
		return "IPsec dropped a clear text packet."
	case STATUS_IPSEC_AUTH_FIREWALL_DROP:
		return "IPsec dropped an incoming ESP packet in authenticated firewall mode.\u00a0 This drop is benign."
	case STATUS_IPSEC_THROTTLE_DROP:
		return "IPsec dropped a packet due to DOS throttle."
	case STATUS_IPSEC_DOSP_BLOCK:
		return "IPsec Dos Protection matched an explicit block rule."
	case STATUS_IPSEC_DOSP_RECEIVED_MULTICAST:
		return "IPsec Dos Protection received an IPsec specific multicast packet which is not allowed."
	case STATUS_IPSEC_DOSP_INVALID_PACKET:
		return "IPsec Dos Protection received an incorrectly formatted packet."
	case STATUS_IPSEC_DOSP_STATE_LOOKUP_FAILED:
		return "IPsec Dos Protection failed to lookup state."
	case STATUS_IPSEC_DOSP_MAX_ENTRIES:
		return "IPsec Dos Protection failed to create state because there are already maximum number of entries allowed by policy."
	case STATUS_IPSEC_DOSP_KEYMOD_NOT_ALLOWED:
		return "IPsec Dos Protection received an IPsec negotiation packet for a keying module which is not allowed by policy."
	case STATUS_IPSEC_DOSP_MAX_PER_IP_RATELIMIT_QUEUES:
		return "IPsec Dos Protection failed to create per internal IP ratelimit queue because there is already maximum number of queues allowed by policy."
	case STATUS_VOLMGR_MIRROR_NOT_SUPPORTED:
		return "The system does not support mirrored volumes."
	case STATUS_VOLMGR_RAID5_NOT_SUPPORTED:
		return "The system does not support RAID-5 volumes."
	case STATUS_VIRTDISK_PROVIDER_NOT_FOUND:
		return "A virtual disk support provider for the specified file was not found."
	case STATUS_VIRTDISK_NOT_VIRTUAL_DISK:
		return "The specified disk is not a virtual disk."
	case STATUS_VHD_PARENT_VHD_ACCESS_DENIED:
		return "The chain of virtual hard disks is inaccessible. The process has not been granted access rights to the parent virtual hard disk for the differencing disk."
	case STATUS_VHD_CHILD_PARENT_SIZE_MISMATCH:
		return "The chain of virtual hard disks is corrupted. There is a mismatch in the virtual sizes of the parent virtual hard disk and differencing disk."
	case STATUS_VHD_DIFFERENCING_CHAIN_CYCLE_DETECTED:
		return "The chain of virtual hard disks is corrupted. A differencing disk is indicated in its own parent chain."
	case STATUS_VHD_DIFFERENCING_CHAIN_ERROR_IN_PARENT:
		return "The chain of virtual hard disks is inaccessible. There was an error opening a virtual hard disk further up the chain."
	}
	return ""
}
