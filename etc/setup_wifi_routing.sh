#!/bin/bash
# Script to set up routing between PrettyFlyForAWifi (10.227.1.0/24) and frodobot (192.168.11.0/24) networks
# This allows devices on PrettyFlyForAWifi to access 192.168.11.1 through this system

echo "Setting up WiFi routing between networks..."

# Enable IP forwarding
echo "Enabling IP forwarding..."
sudo sysctl -w net.ipv4.ip_forward=1

# Add iptables rules for NAT/masquerading
echo "Adding iptables rules..."

# Allow NAT from PrettyFlyForAWifi network to frodobot network
sudo iptables -t nat -A POSTROUTING -s 10.227.1.0/24 -d 192.168.11.0/24 -o wlx00c0cab8bb85 -j MASQUERADE

# Allow forwarding between the interfaces
sudo iptables -A FORWARD -i wlp5s0 -o wlx00c0cab8bb85 -j ACCEPT
sudo iptables -A FORWARD -i wlx00c0cab8bb85 -o wlp5s0 -m state --state RELATED,ESTABLISHED -j ACCEPT

echo "Routing setup complete!"
echo ""
echo "Current network configuration:"
echo "- PrettyFlyForAWifi network (wlp5s0): $(ip addr show wlp5s0 | grep 'inet ' | awk '{print $2}')"
echo "- frodobot network (wlx00c0cab8bb85): $(ip addr show wlx00c0cab8bb85 | grep 'inet ' | awk '{print $2}')"
echo ""
echo "Testing connectivity to 192.168.11.1..."
ping -c 2 192.168.11.1

echo ""
echo "=== Instructions for other devices on PrettyFlyForAWifi network ==="
echo ""
echo "To access 192.168.11.1 from other devices on the PrettyFlyForAWifi network:"
echo ""
echo "Option 1 - Add a static route on each device:"
echo "  Linux: sudo ip route add 192.168.11.0/24 via 10.227.1.113"
echo "  macOS: sudo route -n add -net 192.168.11.0/24 10.227.1.113"
echo "  Windows: route add 192.168.11.0 mask 255.255.255.0 10.227.1.113"
echo ""
echo "To verify the route:"
echo "  Linux: ip route show | grep 192.168.11"
echo "  macOS: netstat -rn | grep 192.168.11"
echo "  Windows: route print | findstr 192.168.11"
echo ""
echo "To remove the route later:"
echo "  Linux: sudo ip route delete 192.168.11.0/24"
echo "  macOS: sudo route -n delete -net 192.168.11.0/24"
echo "  Windows: route delete 192.168.11.0"
echo ""
echo "Option 2 - Configure this on your router (if you have admin access):"
echo "  Add a static route: Network 192.168.11.0/24 -> Gateway 10.227.1.113"
echo ""
echo "This machine (10.227.1.113) is now acting as a gateway between the two networks."