PROTOCOL_XML := /usr/share/wayland-protocols/staging/ext-idle-notify/ext-idle-notify-v1.xml

generate:
	wayland-scanner client-header $(PROTOCOL_XML) ext-idle-notify-v1-client-protocol.h
	wayland-scanner public-code  $(PROTOCOL_XML) ext-idle-notify-v1-protocol.c